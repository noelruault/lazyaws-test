package aws

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	secretsmanagertypes "github.com/aws/aws-sdk-go-v2/service/secretsmanager/types"
)

// SecretSummary represents a secret list entry.
type SecretSummary struct {
	Name            string
	Arn             string
	Description     string
	CreatedAt       *time.Time
	LastChanged     *time.Time
	LastAccessed    *time.Time
	RotationEnabled bool
	NextRotation    *time.Time
	PrimaryRegion   string
	Tags            []secretsmanagertypes.Tag
	HasReplication  bool
	OwningService   string
	KMSKeyID        string
	LastRotated     *time.Time
}

// SecretDetails holds full secret info including value (string only for now).
type SecretDetails struct {
	SecretSummary
	ValueString string
	Versions    []secretsmanagertypes.SecretVersionsListEntry
	Replication []secretsmanagertypes.ReplicationStatusType
	Rotation    *secretsmanagertypes.RotationRulesType
	RotationARN string
	RawJSON     string
}

func (c *Client) ListSecrets(ctx context.Context) ([]SecretSummary, error) {
	if c.Secrets == nil {
		return nil, fmt.Errorf("Secrets Manager client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}

	var items []SecretSummary
	var nextToken *string
	for {
		out, err := c.Secrets.ListSecrets(ctx, &secretsmanager.ListSecretsInput{NextToken: nextToken})
		if err != nil {
			return nil, err
		}
		for _, s := range out.SecretList {
			item := SecretSummary{
				Name:            getString(s.Name),
				Arn:             getString(s.ARN),
				Description:     getString(s.Description),
				CreatedAt:       s.CreatedDate,
				LastChanged:     s.LastChangedDate,
				LastAccessed:    s.LastAccessedDate,
				RotationEnabled: s.RotationEnabled != nil && *s.RotationEnabled,
				NextRotation:    s.NextRotationDate,
				PrimaryRegion:   getString(s.PrimaryRegion),
				Tags:            s.Tags,
				OwningService:   getString(s.OwningService),
				KMSKeyID:        getString(s.KmsKeyId),
				LastRotated:     s.LastRotatedDate,
			}
			items = append(items, item)
		}
		if out.NextToken == nil {
			break
		}
		nextToken = out.NextToken
	}

	return items, nil
}

// GetSecretDetails fetches secret metadata, rotation, versions, replication, tags.
// The plaintext value is fetched separately via GetSecretValueString so viewing
// details never emits a GetSecretValue CloudTrail data event.
func (c *Client) GetSecretDetails(ctx context.Context, name string) (*SecretDetails, error) {
	if c.Secrets == nil {
		return nil, fmt.Errorf("Secrets Manager client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
	}

	desc, err := c.Secrets.DescribeSecret(ctx, &secretsmanager.DescribeSecretInput{SecretId: aws.String(name)})
	if err != nil {
		return nil, err
	}

	// versions (best-effort; the sort tolerates empty)
	var versions []secretsmanagertypes.SecretVersionsListEntry
	versOut, versErr := c.Secrets.ListSecretVersionIds(ctx, &secretsmanager.ListSecretVersionIdsInput{SecretId: aws.String(name), IncludeDeprecated: aws.Bool(true)})
	if versErr == nil && versOut != nil {
		versions = versOut.Versions
	}
	sort.Slice(versions, func(i, j int) bool {
		if versions[i].CreatedDate == nil {
			return false
		}
		if versions[j].CreatedDate == nil {
			return true
		}
		return versions[i].CreatedDate.After(*versions[j].CreatedDate)
	})

	details := &SecretDetails{
		SecretSummary: SecretSummary{
			Name:            getString(desc.Name),
			Arn:             getString(desc.ARN),
			Description:     getString(desc.Description),
			CreatedAt:       desc.CreatedDate,
			LastChanged:     desc.LastChangedDate,
			LastAccessed:    desc.LastAccessedDate,
			RotationEnabled: desc.RotationEnabled != nil && *desc.RotationEnabled,
			NextRotation:    desc.NextRotationDate,
			PrimaryRegion:   getString(desc.PrimaryRegion),
			Tags:            desc.Tags,
			OwningService:   getString(desc.OwningService),
			KMSKeyID:        getString(desc.KmsKeyId),
			LastRotated:     desc.LastRotatedDate,
		},
		Versions:    versions,
		Replication: desc.ReplicationStatus,
		Rotation:    desc.RotationRules,
		RotationARN: getString(desc.RotationLambdaARN),
	}
	if len(desc.ReplicationStatus) > 0 {
		details.HasReplication = true
	}

	return details, nil
}

// GetSecretValueString fetches the plaintext secret value, deferred to the
// moment the user reveals it. Returns the raw string and, when the value is
// JSON, a pretty-printed rendering.
func (c *Client) GetSecretValueString(ctx context.Context, name string) (value string, prettyJSON string, err error) {
	if c.Secrets == nil {
		return "", "", fmt.Errorf("Secrets Manager client not initialized")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
	}

	valOut, err := c.Secrets.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: aws.String(name)})
	if err != nil {
		return "", "", err
	}
	if valOut.SecretString != nil {
		value = *valOut.SecretString
		// pretty JSON if possible
		var anyJSON interface{}
		if err := json.Unmarshal([]byte(value), &anyJSON); err == nil {
			pretty, _ := json.MarshalIndent(anyJSON, "", "  ")
			prettyJSON = string(pretty)
		}
	}
	return value, prettyJSON, nil
}
