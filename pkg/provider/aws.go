package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
)

// AWSProvider implements CloudProvider for real AWS API calls.
type AWSProvider struct {
	cfg aws.Config
}

// NewAWSProvider creates and initializes a new AWSProvider.
func NewAWSProvider(ctx context.Context, region string) (*AWSProvider, error) {
	if region == "" {
		region = "us-east-1"
	}
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}
	return &AWSProvider{cfg: cfg}, nil
}

// FetchResource satisfies the CloudProvider interface by route to appropriate fetcher.
func (p *AWSProvider) FetchResource(ctx context.Context, resourceType string, id string) (map[string]any, error) {
	switch resourceType {
	case "aws_s3_bucket":
		return p.fetchS3Bucket(ctx, id)
	case "aws_instance":
		return p.fetchEC2Instance(ctx, id)
	default:
		return nil, fmt.Errorf("unsupported resource type in AWS provider: %s", resourceType)
	}
}

// fetchS3Bucket fetches actual metadata for an S3 bucket.
func (p *AWSProvider) fetchS3Bucket(ctx context.Context, bucketName string) (map[string]any, error) {
	s3Client := s3.NewFromConfig(p.cfg)

	// Verify if the bucket exists by requesting its location
	loc, err := s3Client.GetBucketLocation(ctx, &s3.GetBucketLocationInput{
		Bucket: aws.String(bucketName),
	})
	if err != nil {
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) {
			if apiErr.ErrorCode() == "NoSuchBucket" || apiErr.ErrorCode() == "NotFound" {
				return nil, ResourceNotFoundError{Type: "aws_s3_bucket", ID: bucketName}
			}
		}
		// Fallback check for standard 404
		if strings.Contains(err.Error(), "NoSuchBucket") || strings.Contains(err.Error(), "NotFound") {
			return nil, ResourceNotFoundError{Type: "aws_s3_bucket", ID: bucketName}
		}
		return nil, fmt.Errorf("failed to fetch S3 bucket location: %w", err)
	}

	// Fetch tags
	tagsMap := make(map[string]any)
	tagsResp, err := s3Client.GetBucketTagging(ctx, &s3.GetBucketTaggingInput{
		Bucket: aws.String(bucketName),
	})
	if err == nil {
		for _, tag := range tagsResp.TagSet {
			tagsMap[aws.ToString(tag.Key)] = aws.ToString(tag.Value)
		}
	} else {
		// Ignore NoSuchTagSet error (which means there are no tags)
		var apiErr smithy.APIError
		if !errors.As(err, &apiErr) || apiErr.ErrorCode() != "NoSuchTagSet" {
			// If it's a critical auth or api error, we shouldn't silence it
			if !strings.Contains(err.Error(), "NoSuchTagSet") {
				return nil, fmt.Errorf("failed to fetch S3 bucket tags: %w", err)
			}
		}
	}

	// Normalize S3 bucket region output
	region := string(loc.LocationConstraint)
	if region == "" {
		region = "us-east-1" // S3 default for empty location constraint is us-east-1
	}

	result := map[string]any{
		"id":     bucketName,
		"bucket": bucketName,
		"arn":    fmt.Sprintf("arn:aws:s3:::%s", bucketName),
		"region": region,
		"tags":   tagsMap,
	}

	return result, nil
}

// fetchEC2Instance fetches actual metadata for an EC2 instance.
func (p *AWSProvider) fetchEC2Instance(ctx context.Context, instanceID string) (map[string]any, error) {
	ec2Client := ec2.NewFromConfig(p.cfg)

	resp, err := ec2Client.DescribeInstances(ctx, &ec2.DescribeInstancesInput{
		InstanceIds: []string{instanceID},
	})
	if err != nil {
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) {
			if apiErr.ErrorCode() == "InvalidInstanceID.NotFound" || apiErr.ErrorCode() == "InvalidInstanceID.Malformed" {
				return nil, ResourceNotFoundError{Type: "aws_instance", ID: instanceID}
			}
		}
		if strings.Contains(err.Error(), "NotFound") {
			return nil, ResourceNotFoundError{Type: "aws_instance", ID: instanceID}
		}
		return nil, fmt.Errorf("failed to describe EC2 instance: %w", err)
	}

	if len(resp.Reservations) == 0 || len(resp.Reservations[0].Instances) == 0 {
		return nil, ResourceNotFoundError{Type: "aws_instance", ID: instanceID}
	}

	inst := resp.Reservations[0].Instances[0]

	// Terminated instances are considered "deleted" from the infrastructure
	if inst.State != nil && inst.State.Name == ec2types.InstanceStateNameTerminated {
		return nil, ResourceNotFoundError{Type: "aws_instance", ID: instanceID}
	}

	// Extract tags
	tagsMap := make(map[string]any)
	for _, tag := range inst.Tags {
		tagsMap[aws.ToString(tag.Key)] = aws.ToString(tag.Value)
	}

	result := map[string]any{
		"id":            aws.ToString(inst.InstanceId),
		"ami":           aws.ToString(inst.ImageId),
		"instance_type": string(inst.InstanceType),
		"tags":          tagsMap,
	}

	if inst.KeyName != nil {
		result["key_name"] = aws.ToString(inst.KeyName)
	}

	return result, nil
}

// ListResources satisfies the CloudProvider interface by listing S3 buckets or EC2 instances.
func (p *AWSProvider) ListResources(ctx context.Context, resourceType string) ([]string, error) {
	switch resourceType {
	case "aws_s3_bucket":
		s3Client := s3.NewFromConfig(p.cfg)
		resp, err := s3Client.ListBuckets(ctx, &s3.ListBucketsInput{})
		if err != nil {
			return nil, fmt.Errorf("failed to list S3 buckets: %w", err)
		}
		var ids []string
		for _, b := range resp.Buckets {
			ids = append(ids, aws.ToString(b.Name))
		}
		return ids, nil
	case "aws_instance":
		ec2Client := ec2.NewFromConfig(p.cfg)
		resp, err := ec2Client.DescribeInstances(ctx, &ec2.DescribeInstancesInput{})
		if err != nil {
			return nil, fmt.Errorf("failed to list EC2 instances: %w", err)
		}
		var ids []string
		for _, res := range resp.Reservations {
			for _, inst := range res.Instances {
				// Skip terminated instances
				if inst.State != nil && inst.State.Name != ec2types.InstanceStateNameTerminated {
					ids = append(ids, aws.ToString(inst.InstanceId))
				}
			}
		}
		return ids, nil
	default:
		return nil, nil // Return empty list for unsupported types rather than erroring out
	}
}
