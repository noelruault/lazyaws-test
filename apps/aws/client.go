package aws

import (
	"context"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/applicationautoscaling"
	"github.com/aws/aws-sdk-go-v2/service/autoscaling"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/codedeploy"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2instanceconnect"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/eks"
	"github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

// Config represents basic AWS client configuration.
type Config struct {
	Region string
}

// Client wraps AWS service clients
type Client struct {
	EC2                    *ec2.Client
	EC2InstanceConnect     *ec2instanceconnect.Client
	S3                     *s3.Client
	EKS                    *eks.Client
	ECS                    *ecs.Client
	ECR                    *ecr.Client
	Secrets                *secretsmanager.Client
	SSM                    *ssm.Client
	CloudWatch             *cloudwatch.Client
	CloudWatchLogs         *cloudwatchlogs.Client
	ELBv2                  *elasticloadbalancingv2.Client
	CodeDeploy             *codedeploy.Client
	ApplicationAutoScaling *applicationautoscaling.Client
	AutoScaling            *autoscaling.Client
	STS                    *sts.Client
	Region                 string
	AccountID              string
}

// newClientFromConfig builds a Client with all service clients from a resolved config.
func newClientFromConfig(cfg aws.Config) *Client {
	return &Client{
		EC2:                    ec2.NewFromConfig(cfg),
		EC2InstanceConnect:     ec2instanceconnect.NewFromConfig(cfg),
		S3:                     s3.NewFromConfig(cfg),
		EKS:                    eks.NewFromConfig(cfg),
		ECS:                    ecs.NewFromConfig(cfg),
		ECR:                    ecr.NewFromConfig(cfg),
		Secrets:                secretsmanager.NewFromConfig(cfg),
		SSM:                    ssm.NewFromConfig(cfg),
		CloudWatch:             cloudwatch.NewFromConfig(cfg),
		CloudWatchLogs:         cloudwatchlogs.NewFromConfig(cfg),
		ELBv2:                  elasticloadbalancingv2.NewFromConfig(cfg),
		CodeDeploy:             codedeploy.NewFromConfig(cfg),
		ApplicationAutoScaling: applicationautoscaling.NewFromConfig(cfg),
		AutoScaling:            autoscaling.NewFromConfig(cfg),
		STS:                    sts.NewFromConfig(cfg),
		Region:                 cfg.Region,
	}
}

// NewClient creates a new AWS client with the default configuration
func NewClient(ctx context.Context, appConfig *Config) (*Client, error) {
	// Synchronous startup path: keep the budget short so the UI appears fast.
	ctx, cancel := withDefaultTimeout(ctx, 3*time.Second)
	defer cancel()

	if appConfig == nil {
		appConfig = &Config{}
	}

	if cfg, ok := loadCachedAWSConfig(ctx, currentProfile(), appConfig.Region); ok {
		client := newClientFromConfig(cfg)
		if err := client.loadAccountIdentity(ctx); err == nil {
			return client, nil
		}
		// Cached creds failed the identity check; fall through to full resolution and resave.
	}

	loadOptions := []func(*awsconfig.LoadOptions) error{}
	if appConfig.Region != "" {
		loadOptions = append(loadOptions, awsconfig.WithRegion(appConfig.Region))
	}

	cfg, err := awsconfig.LoadDefaultConfig(ctx, loadOptions...)
	if err != nil {
		return nil, err
	}
	cfg, err = ensureRegion(cfg)
	if err != nil {
		return nil, err
	}
	_ = saveCachedCredentials(ctx, currentProfile(), cfg)

	client := newClientFromConfig(cfg)

	// Try to get account identity
	_ = client.loadAccountIdentity(ctx)

	return client, nil
}

// NewClientWithProfile creates a new AWS client with a specific profile
func NewClientWithProfile(ctx context.Context, profile, region string) (*Client, error) {
	ctx, cancel := withDefaultTimeout(ctx, 15*time.Second)
	defer cancel()

	// Try cached creds first (avoid full auth).
	if cfg, ok := loadCachedAWSConfig(ctx, profile, region); ok {
		client := newClientFromConfig(cfg)
		if err := client.loadAccountIdentity(ctx); err == nil {
			return client, nil
		}
		// Cached creds failed the identity check; fall through to full resolution and resave.
	}

	loadOptions := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithSharedConfigProfile(profile),
	}
	if region != "" {
		loadOptions = append(loadOptions, awsconfig.WithRegion(region))
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, loadOptions...)
	if err != nil {
		return nil, err
	}
	cfg, err = ensureRegion(cfg)
	if err != nil {
		return nil, err
	}
	_ = saveCachedCredentials(ctx, profile, cfg)

	client := newClientFromConfig(cfg)

	// Try to get account identity
	_ = client.loadAccountIdentity(ctx)

	return client, nil
}

// GetRegion returns the configured AWS region
func (c *Client) GetRegion() string {
	return c.Region
}

// GetAccountID returns the AWS account ID
func (c *Client) GetAccountID() string {
	return c.AccountID
}

// RefreshAccountIdentity re-runs the STS caller-identity probe, e.g. after a
// profile switch.
func (c *Client) RefreshAccountIdentity(ctx context.Context) error {
	return c.loadAccountIdentity(ctx)
}

// loadAccountIdentity loads the account ID using STS GetCallerIdentity
func (c *Client) loadAccountIdentity(ctx context.Context) error {
	if c.STS == nil {
		return nil
	}

	// Unconditional timeout: Go keeps the earlier of parent/child deadlines, so
	// the validity probe stays bounded even under a larger caller budget.
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	resp, err := c.STS.GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return err
	}

	if resp.Account != nil {
		c.AccountID = *resp.Account
	}

	return nil
}

func ensureRegion(cfg aws.Config) (aws.Config, error) {
	if cfg.Region == "" {
		return aws.Config{}, fmt.Errorf("no AWS region configured: set region in ~/.aws/config, AWS_REGION, or -region")
	}
	return cfg, nil
}

func withDefaultTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, d)
}

// ListECRRepositories returns ECR repository names.
func (c *Client) ListECRRepositories(ctx context.Context) ([]string, error) {
	if c.ECR == nil {
		return nil, fmt.Errorf("ECR client not initialized")
	}
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) <= 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
	}
	var repos []string
	var nextToken *string
	for {
		out, err := c.ECR.DescribeRepositories(ctx, &ecr.DescribeRepositoriesInput{
			NextToken: nextToken,
		})
		if err != nil {
			return nil, err
		}
		for _, r := range out.Repositories {
			if r.RepositoryName != nil {
				repos = append(repos, *r.RepositoryName)
			}
		}
		if out.NextToken == nil {
			break
		}
		nextToken = out.NextToken
	}
	return repos, nil
}
