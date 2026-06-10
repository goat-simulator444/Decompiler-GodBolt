variable "aws_region" {
  description = "Primary AWS region for DynamoDB, S3, API Gateway, Lambda, and SQS."
  type        = string
  default     = "ap-south-1"
}

variable "project_name" {
  description = "Project prefix used for naming resources."
  type        = string
  default     = "fake-godbolt"
}

variable "environment" {
  description = "Environment name such as staging or prod."
  type        = string
  default     = "staging"
}

variable "share_ttl_days" {
  description = "TTL for share links and state blobs in days."
  type        = number
  default     = 30
}

variable "s3_force_destroy" {
  description = "Set true to allow destroying non-empty blob bucket in non-prod environments."
  type        = bool
  default     = false
}

variable "s3_allowed_origins" {
  description = "CORS origins allowed for pre-signed direct uploads."
  type        = list(string)
  default     = ["*"]
}

variable "lambda_package_path" {
  description = "Path to zip artifact for shortlink lambda function."
  type        = string
  default     = "./artifacts/share_api.zip"
}

variable "lambda_runtime" {
  description = "Lambda runtime for the share API handler."
  type        = string
  default     = "provided.al2023"
}

variable "lambda_handler" {
  description = "Lambda handler symbol."
  type        = string
  default     = "bootstrap"
}

variable "lambda_timeout_seconds" {
  description = "Lambda timeout in seconds."
  type        = number
  default     = 15
}

variable "lambda_memory_mb" {
  description = "Lambda memory size in MB."
  type        = number
  default     = 512
}

variable "post_rate_limit_per_5min" {
  description = "WAF rate limit for POST requests per IP over 5-minute windows."
  type        = number
  default     = 1200
}

variable "cloudfront_price_class" {
  description = "CloudFront price class for distribution cost/performance trade-off."
  type        = string
  default     = "PriceClass_100"
}
