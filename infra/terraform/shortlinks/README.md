# Shortlink AWS Stack (Terraform)

This stack provisions an AWS-native shortlink architecture aligned with the Compiler Explorer-style sharing design:

- S3 content-addressable blob storage for serialized state
- DynamoDB lookup table with string partition key and TTL
- Lambda shortlink API compute layer
- API Gateway HTTP routes for create/read/upload-url
- SQS overflow queue + DLQ for large payload workflows
- CloudFront edge caching over read/write paths
- WAF rate-limit guard on POST /shortlink traffic

## Prerequisites

1. Terraform >= 1.6
2. AWS credentials configured
3. Lambda zip artifact available at `lambda_package_path`

## Usage

```bash
cd infra/terraform/shortlinks
terraform init
terraform plan -var="project_name=fake-godbolt" -var="environment=staging"
terraform apply -var="project_name=fake-godbolt" -var="environment=staging"
```

## Important Variables

- `share_ttl_days` (default: `30`)
- `lambda_package_path` (default: `./artifacts/share_api.zip`)
- `post_rate_limit_per_5min` (default: `1200`)
- `cloudfront_price_class` (default: `PriceClass_100`)

## Route Contract

Provisioned API routes:

- `POST /shortlink`
- `GET /shortlink/{id}`
- `POST /shortlink/upload-url`

The read route is JSON-only by contract.
