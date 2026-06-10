locals {
  name_prefix = lower(replace("${var.project_name}-${var.environment}", "_", "-"))
  tags = {
    Project     = var.project_name
    Environment = var.environment
    ManagedBy   = "terraform"
  }
}

resource "random_string" "bucket_suffix" {
  length  = 6
  upper   = false
  special = false
}

resource "aws_s3_bucket" "state_blobs" {
  bucket        = "${local.name_prefix}-state-${random_string.bucket_suffix.result}"
  force_destroy = var.s3_force_destroy

  tags = local.tags
}

resource "aws_s3_bucket_versioning" "state_blobs" {
  bucket = aws_s3_bucket.state_blobs.id

  versioning_configuration {
    status = "Enabled"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "state_blobs" {
  bucket = aws_s3_bucket.state_blobs.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

resource "aws_s3_bucket_public_access_block" "state_blobs" {
  bucket                  = aws_s3_bucket.state_blobs.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_cors_configuration" "state_blobs" {
  bucket = aws_s3_bucket.state_blobs.id

  cors_rule {
    allowed_headers = ["*"]
    allowed_methods = ["GET", "HEAD", "PUT"]
    allowed_origins = var.s3_allowed_origins
    expose_headers  = ["ETag"]
    max_age_seconds = 3600
  }
}

resource "aws_s3_bucket_lifecycle_configuration" "state_blobs" {
  bucket = aws_s3_bucket.state_blobs.id

  rule {
    id     = "expire-share-blobs"
    status = "Enabled"

    expiration {
      days = var.share_ttl_days
    }

    noncurrent_version_expiration {
      noncurrent_days = var.share_ttl_days
    }
  }
}

resource "aws_dynamodb_table" "shortlinks" {
  name         = "${local.name_prefix}-shortlinks"
  billing_mode = "PAY_PER_REQUEST"
  hash_key     = "short_id"

  attribute {
    name = "short_id"
    type = "S"
  }

  attribute {
    name = "payload_hash"
    type = "S"
  }

  ttl {
    attribute_name = "expires_at"
    enabled        = true
  }

  global_secondary_index {
    name            = "payload-hash-index"
    hash_key        = "payload_hash"
    projection_type = "ALL"
  }

  tags = local.tags
}

resource "aws_sqs_queue" "overflow_dlq" {
  name                      = "${local.name_prefix}-shortlink-overflow-dlq"
  message_retention_seconds = 1209600
  tags                      = local.tags
}

resource "aws_sqs_queue" "overflow" {
  name                      = "${local.name_prefix}-shortlink-overflow"
  message_retention_seconds = 345600
  visibility_timeout_seconds = 120

  redrive_policy = jsonencode({
    deadLetterTargetArn = aws_sqs_queue.overflow_dlq.arn
    maxReceiveCount     = 5
  })

  tags = local.tags
}

data "aws_iam_policy_document" "lambda_assume" {
  statement {
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["lambda.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "share_api" {
  name               = "${local.name_prefix}-share-api-role"
  assume_role_policy = data.aws_iam_policy_document.lambda_assume.json
  tags               = local.tags
}

data "aws_iam_policy_document" "share_api" {
  statement {
    sid = "CloudWatchLogs"
    actions = [
      "logs:CreateLogGroup",
      "logs:CreateLogStream",
      "logs:PutLogEvents"
    ]
    resources = ["arn:aws:logs:*:*:*"]
  }

  statement {
    sid = "DynamoDBAccess"
    actions = [
      "dynamodb:ConditionCheckItem",
      "dynamodb:DeleteItem",
      "dynamodb:GetItem",
      "dynamodb:PutItem",
      "dynamodb:Query",
      "dynamodb:UpdateItem"
    ]
    resources = [
      aws_dynamodb_table.shortlinks.arn,
      "${aws_dynamodb_table.shortlinks.arn}/index/*"
    ]
  }

  statement {
    sid = "S3BlobAccess"
    actions = [
      "s3:GetObject",
      "s3:PutObject",
      "s3:AbortMultipartUpload"
    ]
    resources = ["${aws_s3_bucket.state_blobs.arn}/*"]
  }

  statement {
    sid = "SqsOverflowAccess"
    actions = [
      "sqs:GetQueueAttributes",
      "sqs:SendMessage"
    ]
    resources = [aws_sqs_queue.overflow.arn]
  }
}

resource "aws_iam_role_policy" "share_api" {
  name   = "${local.name_prefix}-share-api-policy"
  role   = aws_iam_role.share_api.id
  policy = data.aws_iam_policy_document.share_api.json
}

resource "aws_lambda_function" "share_api" {
  function_name = "${local.name_prefix}-share-api"
  role          = aws_iam_role.share_api.arn
  runtime       = var.lambda_runtime
  handler       = var.lambda_handler
  filename      = var.lambda_package_path
  timeout       = var.lambda_timeout_seconds
  memory_size   = var.lambda_memory_mb

  environment {
    variables = {
      SHORTLINK_TABLE          = aws_dynamodb_table.shortlinks.name
      SHORTLINK_HASH_INDEX     = "payload-hash-index"
      BLOB_BUCKET              = aws_s3_bucket.state_blobs.bucket
      BLOB_TTL_DAYS            = tostring(var.share_ttl_days)
      OVERFLOW_QUEUE_URL       = aws_sqs_queue.overflow.url
      SHORTLINK_EXPIRY_SECONDS = tostring(var.share_ttl_days * 24 * 60 * 60)
    }
  }

  tags = local.tags
}

resource "aws_apigatewayv2_api" "shortlinks" {
  name          = "${local.name_prefix}-shortlinks"
  protocol_type = "HTTP"
  tags          = local.tags
}

resource "aws_apigatewayv2_integration" "share_api" {
  api_id                 = aws_apigatewayv2_api.shortlinks.id
  integration_type       = "AWS_PROXY"
  integration_uri        = aws_lambda_function.share_api.arn
  integration_method     = "POST"
  payload_format_version = "2.0"
  timeout_milliseconds   = 29000
}

resource "aws_apigatewayv2_route" "create_shortlink" {
  api_id    = aws_apigatewayv2_api.shortlinks.id
  route_key = "POST /shortlink"
  target    = "integrations/${aws_apigatewayv2_integration.share_api.id}"
}

resource "aws_apigatewayv2_route" "get_shortlink" {
  api_id    = aws_apigatewayv2_api.shortlinks.id
  route_key = "GET /shortlink/{id}"
  target    = "integrations/${aws_apigatewayv2_integration.share_api.id}"
}

resource "aws_apigatewayv2_route" "create_presigned_upload" {
  api_id    = aws_apigatewayv2_api.shortlinks.id
  route_key = "POST /shortlink/upload-url"
  target    = "integrations/${aws_apigatewayv2_integration.share_api.id}"
}

resource "aws_apigatewayv2_stage" "shortlinks" {
  api_id      = aws_apigatewayv2_api.shortlinks.id
  name        = "$default"
  auto_deploy = true
  tags        = local.tags
}

resource "aws_lambda_permission" "allow_apigw" {
  statement_id  = "AllowExecutionFromAPIGateway"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.share_api.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.shortlinks.execution_arn}/*/*"
}

locals {
  api_origin_domain = trimsuffix(
    replace(aws_apigatewayv2_stage.shortlinks.invoke_url, "https://", ""),
    "/${aws_apigatewayv2_stage.shortlinks.name}"
  )
}

data "aws_cloudfront_cache_policy" "caching_optimized" {
  name = "Managed-CachingOptimized"
}

data "aws_cloudfront_origin_request_policy" "all_viewer_except_host_header" {
  name = "Managed-AllViewerExceptHostHeader"
}

resource "aws_wafv2_web_acl" "shortlinks" {
  provider = aws.us_east_1

  name  = "${local.name_prefix}-shortlinks"
  scope = "CLOUDFRONT"

  default_action {
    allow {}
  }

  rule {
    name     = "rate-limit-post-shortlink"
    priority = 1

    action {
      block {}
    }

    statement {
      rate_based_statement {
        limit              = var.post_rate_limit_per_5min
        aggregate_key_type = "IP"

        scope_down_statement {
          and_statement {
            statement {
              byte_match_statement {
                search_string         = "POST"
                positional_constraint = "EXACTLY"

                field_to_match {
                  method {}
                }

                text_transformation {
                  priority = 0
                  type     = "NONE"
                }
              }
            }

            statement {
              byte_match_statement {
                search_string         = "/shortlink"
                positional_constraint = "STARTS_WITH"

                field_to_match {
                  uri_path {}
                }

                text_transformation {
                  priority = 0
                  type     = "NONE"
                }
              }
            }
          }
        }
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = true
      metric_name                = "rate-limit-post-shortlink"
      sampled_requests_enabled   = true
    }
  }

  visibility_config {
    cloudwatch_metrics_enabled = true
    metric_name                = "shortlinks-web-acl"
    sampled_requests_enabled   = true
  }

  tags = local.tags
}

resource "aws_cloudfront_distribution" "shortlinks" {
  enabled         = true
  is_ipv6_enabled = true
  comment         = "Shortlink API distribution for ${local.name_prefix}"
  price_class     = var.cloudfront_price_class
  web_acl_id      = aws_wafv2_web_acl.shortlinks.arn

  origin {
    domain_name = local.api_origin_domain
    origin_id   = "shortlink-api"
    origin_path = "/${aws_apigatewayv2_stage.shortlinks.name}"

    custom_origin_config {
      http_port              = 80
      https_port             = 443
      origin_protocol_policy = "https-only"
      origin_ssl_protocols   = ["TLSv1.2"]
    }
  }

  default_cache_behavior {
    target_origin_id       = "shortlink-api"
    viewer_protocol_policy = "redirect-to-https"
    compress               = true

    allowed_methods = ["GET", "HEAD", "OPTIONS", "PUT", "POST", "PATCH", "DELETE"]
    cached_methods  = ["GET", "HEAD"]

    cache_policy_id          = data.aws_cloudfront_cache_policy.caching_optimized.id
    origin_request_policy_id = data.aws_cloudfront_origin_request_policy.all_viewer_except_host_header.id
  }

  ordered_cache_behavior {
    path_pattern           = "/shortlink/*"
    target_origin_id       = "shortlink-api"
    viewer_protocol_policy = "redirect-to-https"
    compress               = true

    allowed_methods = ["GET", "HEAD", "OPTIONS", "PUT", "POST", "PATCH", "DELETE"]
    cached_methods  = ["GET", "HEAD"]

    cache_policy_id          = data.aws_cloudfront_cache_policy.caching_optimized.id
    origin_request_policy_id = data.aws_cloudfront_origin_request_policy.all_viewer_except_host_header.id
  }

  restrictions {
    geo_restriction {
      restriction_type = "none"
    }
  }

  viewer_certificate {
    cloudfront_default_certificate = true
  }

  tags = local.tags
}
