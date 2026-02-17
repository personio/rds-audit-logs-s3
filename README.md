# rds-audit-logs-s3

Serverless application to ingest RDS audit logs from RDS to S3.

Supports **MySQL**, **MariaDB** RDS instances and **Aurora MySQL** instances.

This application uses the following AWS resources:
* DynamoDB for storing timestamps (encrypted at rest with SSE)
* Lambda for running the code (with X-Ray tracing and reserved concurrency)
* S3 for storing the log data (not part of the application, must be provided as input)
* Optional KMS encryption for S3 uploads

An instance of the application has to be set up for each database you want to get audit logs for.
Each Lambda function is called periodically by CloudWatch events.

The ingestion process is as follows:
1. Get latest timestamp (timestamp of latest processed log file) from DynamoDB
2. Use timestamp to get next audit log file (which must already be rotated)
3. Abort if no log file has been found
4. Get all log data for log file
5. Check if log file has been rotated in the meantime and retry if that is the case
6. Parse all log data for log file
7. Write log data to S3 (using the timestamp and the date as part of the key -> "Athena layout")
8. Save timestamp in DynamoDB
9. Continue at 2.

## Parameters

| Parameter | Description | Default |
|-----------|-------------|---------|
| `Name` | Name to use for created AWS resources | (required) |
| `BucketName` | Name of the S3 bucket where logs should be stored | (required) |
| `RdsInstanceIdentifier` | DB identifier of the RDS instance to get logs from | (required) |
| `KmsKeyArn` | ARN of the KMS key used for S3 encryption (optional) | `""` |
| `LambdaDebug` | Whether to enable debug logs in the Lambda function | `false` |
| `LambdaMemorySize` | Memory for the Lambda function in MB (128-10240) | `512` |
| `LambdaTimeout` | Timeout of the Lambda function in seconds | `900` |
| `LambdaTriggerRate` | Rate for triggering the Lambda function in minutes | `15` |
| `LambdaLogRetention` | Number of days to retain Lambda function logs | `30` |
| `LambdaReservedConcurrency` | Reserved concurrent executions for the Lambda function (1-10) | `1` |

## Database setup

### MySQL / MariaDB RDS

Make sure to enable audit logs in the RDS instance as described in [https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/Appendix.MySQL.Options.AuditPlugin.html](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/Appendix.MySQL.Options.AuditPlugin.html).
Also ensure to keep enough rotations of the audit logs to allow the Lambda function to get all logs which were written during the interval the Lambda function is invoked.
Use the options `SERVER_AUDIT_FILE_ROTATE_SIZE` & `SERVER_AUDIT_FILE_ROTATIONS` to configure this.

### Aurora MySQL

Enable the Advanced Auditing feature by setting the following DB cluster parameter group options:
* `server_audit_logging` = `1`
* `server_audit_events` = `CONNECT,QUERY,QUERY_DCL,QUERY_DDL,QUERY_DML,TABLE` (adjust as needed)

See the [Aurora MySQL Advanced Auditing documentation](https://docs.aws.amazon.com/AmazonRDS/latest/AuroraUserGuide/AuroraMySQL.Auditing.html) for details.

Note: Provide the **DB instance identifier** (not the cluster identifier) as the `RdsInstanceIdentifier` parameter. The engine type is automatically detected at runtime via `DescribeDBInstances`.

## Example setup using Terraform

```hcl-terraform
locals {
  sar_application         = "arn:aws:serverlessrepo:eu-central-1:640663510286:applications/rds-audit-logs-s3"
  sar_application_version = "0.0.2"
  rds_instance_identifier = "mydb"
}

resource "aws_cloudformation_stack" "rds-audit-logs" {
  name = "rds-audit-logs-${local.rds_instance_identifier}"

  template_body = file("${path.module}/cf_template.yaml")

  parameters = {
    Name                    = "rds-audit-logs-${local.rds_instance_identifier}"
    BucketName              = aws_s3_bucket.rds_audit_logs.id
    RdsInstanceIdentifier   = local.rds_instance_identifier
    SarApplication          = local.sar_application
    SarApplicationVersion   = local.sar_application_version
    KmsKeyArn               = ""  # Optional: ARN of KMS key for S3 encryption
    LambdaReservedConcurrency = 1
  }

  capabilities = ["CAPABILITY_AUTO_EXPAND", "CAPABILITY_IAM"]
}

resource "aws_s3_bucket" "rds_audit_logs" {
  bucket = "rds-audit-logs"
  acl    = "private"
}
```

```yaml
# cf_template.yaml
AWSTemplateFormatVersion: '2010-09-09'
Transform: AWS::Serverless-2016-10-31

Parameters:
  Name:
    Type: String
  BucketName:
    Type: String
  RdsInstanceIdentifier:
    Type: String
  SarApplication:
    Type: String
  SarApplicationVersion:
    Type: String

Resources:
  RdsAuditLogsS3Application:
    Type: AWS::Serverless::Application
    Properties:
      Location:
        ApplicationId: !Ref SarApplication
        SemanticVersion: !Ref SarApplicationVersion
      Parameters:
        Name: !Ref Name
        BucketName: !Ref BucketName
        RdsInstanceIdentifier: !Ref RdsInstanceIdentifier
      TimeoutInMinutes: 5
```

## Example setup using Cloudformation

```yaml
AWSTemplateFormatVersion: '2010-09-09'
Transform: AWS::Serverless-2016-10-31

Parameters:
  RdsInstanceIdentifier:
    Type: String
    Default: "mydb"
  SarApplication:
    Type: String
    Default: "arn:aws:serverlessrepo:eu-central-1:640663510286:applications/rds-audit-logs-s3"
  SarApplicationVersion:
    Type: String
    Default: "0.0.2"

Resources:
  RdsAuditLogsS3Application:
    Type: AWS::Serverless::Application
    Properties:
      Location:
        ApplicationId: !Ref SarApplication
        SemanticVersion: !Ref SarApplicationVersion
      Parameters:
        Name: !Sub "rds-audit-logs-${RdsInstanceIdentifier}"
        BucketName: !Ref S3Bucket
        RdsInstanceIdentifier: !Ref RdsInstanceIdentifier
      TimeoutInMinutes: 5
  S3Bucket:
    Type: AWS::S3::Bucket
    Properties:
      BucketName: "rds-audit-logs"
      AccessControl: "private"
```

## Development

### Requirements
* python3
* go 1.22+

### Running the unit tests

```
make test
```

### Building and packaging the project

```
make package
```

### Releasing a new version

Create a new version tag with git and push the tag to Github:
```
git tag vx.x.x
git push origin vx.x.x
```

A new release in Github will automatically be created and the code will be published to the AWS Serverless Application Repository
