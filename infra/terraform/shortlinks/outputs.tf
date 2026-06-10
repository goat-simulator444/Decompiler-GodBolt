output "state_bucket_name" {
  description = "S3 bucket used for state blob storage."
  value       = aws_s3_bucket.state_blobs.bucket
}

output "shortlink_table_name" {
  description = "DynamoDB table name for shortlink routing metadata."
  value       = aws_dynamodb_table.shortlinks.name
}

output "overflow_queue_url" {
  description = "SQS overflow queue URL for large payload handling workflows."
  value       = aws_sqs_queue.overflow.url
}

output "api_invoke_url" {
  description = "Direct API Gateway invoke URL."
  value       = aws_apigatewayv2_stage.shortlinks.invoke_url
}

output "cloudfront_domain_name" {
  description = "CloudFront domain serving shortlink read/write routes."
  value       = aws_cloudfront_distribution.shortlinks.domain_name
}

output "shortlink_create_endpoint" {
  description = "CloudFront endpoint for creating shortlinks."
  value       = "https://${aws_cloudfront_distribution.shortlinks.domain_name}/shortlink"
}
