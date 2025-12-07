package ui

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/sts"
	awsapp "github.com/noelruault/lazyawschic/apps/aws"
)

func loadAccountData(ctx context.Context, client *awsapp.Client) ([]string, error) {
	timeoutCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ctx = timeoutCtx

	accountID := client.GetAccountID()
	accountName := client.GetAccountName()
	region := client.GetRegion()

	// Refresh identity if missing.
	if accountID == "" && client.STS != nil {
		if resp, err := client.STS.GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{}); err == nil && resp.Account != nil {
			accountID = *resp.Account
		}
	}

	var items []string
	if accountName != "" {
		items = append(items, "Name: "+accountName)
	}
	if accountID != "" {
		items = append(items, "Account ID: "+accountID)
	}
	if region != "" {
		items = append(items, "Region: "+region)
	}

	return withFallback(items, "No account identity found"), nil
}

func loadEC2Data(ctx context.Context, client *awsapp.Client) ([]string, error) {
	timeoutCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ctx = timeoutCtx

	instances, err := client.ListInstances(ctx)
	if err != nil {
		return nil, err
	}

	sort.Slice(instances, func(i, j int) bool {
		left := instances[i].Name
		if left == "" {
			left = instances[i].ID
		}
		right := instances[j].Name
		if right == "" {
			right = instances[j].ID
		}
		return left < right
	})

	var items []string
	for _, inst := range instances {
		label := inst.Name
		if label == "" {
			label = inst.ID
		}
		line := fmt.Sprintf("%s (%s)", label, inst.State)
		switch {
		case inst.PublicIP != "":
			line += " " + inst.PublicIP
		case inst.PrivateIP != "":
			line += " " + inst.PrivateIP
		}
		items = append(items, line)
		if len(items) >= maxListChunk {
			break
		}
	}

	return withFallback(items, "No instances found"), nil
}

func loadECRData(ctx context.Context, client *awsapp.Client) ([]string, error) {
	timeoutCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ctx = timeoutCtx

	repos, err := client.ListECRRepositories(ctx)
	if err != nil {
		return nil, err
	}

	sort.Strings(repos)
	return withFallback(limitItems(repos, maxListChunk), "No repositories found"), nil
}

func loadEKSData(ctx context.Context, client *awsapp.Client) ([]string, error) {
	timeoutCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ctx = timeoutCtx

	clusters, err := client.ListEKSClusters(ctx)
	if err != nil {
		return nil, err
	}

	sort.Slice(clusters, func(i, j int) bool { return clusters[i].Name < clusters[j].Name })

	var items []string
	for _, cluster := range clusters {
		line := fmt.Sprintf("%s (%s)", cluster.Name, cluster.Status)
		if cluster.NodeCount > 0 {
			line += fmt.Sprintf(" nodes:%d", cluster.NodeCount)
		}
		items = append(items, line)
		if len(items) >= maxListChunk {
			break
		}
	}

	return withFallback(items, "No clusters found"), nil
}

func loadECSData(ctx context.Context, client *awsapp.Client) ([]string, error) {
	timeoutCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ctx = timeoutCtx

	clusters, err := client.ListECSClusters(ctx)
	if err != nil {
		return nil, err
	}

	sort.Slice(clusters, func(i, j int) bool { return clusters[i].Name < clusters[j].Name })

	var items []string
	for _, c := range clusters {
		line := fmt.Sprintf("%s (%s)", c.Name, c.Status)
		if c.ActiveServicesCount > 0 {
			line += fmt.Sprintf(" services:%d", c.ActiveServicesCount)
		}
		if c.RunningTasksCount > 0 {
			line += fmt.Sprintf(" running:%d", c.RunningTasksCount)
		}
		items = append(items, line)
		if len(items) >= maxListChunk {
			break
		}
	}

	return withFallback(items, "No ECS clusters found"), nil
}

func loadS3Data(ctx context.Context, client *awsapp.Client) ([]string, error) {
	timeoutCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ctx = timeoutCtx

	buckets, err := client.ListBuckets(ctx)
	if err != nil {
		return nil, err
	}

	sort.Slice(buckets, func(i, j int) bool { return buckets[i].Name < buckets[j].Name })

	var items []string
	for _, b := range buckets {
		line := b.Name
		if len(b.CreationDate) >= 10 {
			line += " (" + b.CreationDate[:10] + ")"
		}
		items = append(items, line)
		if len(items) >= maxListChunk {
			break
		}
	}

	return withFallback(items, "No buckets found"), nil
}

func loadSecretsData(ctx context.Context, client *awsapp.Client) ([]string, error) {
	timeoutCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ctx = timeoutCtx

	secrets, err := client.ListSecrets(ctx)
	if err != nil {
		return nil, err
	}

	sort.Slice(secrets, func(i, j int) bool { return secrets[i].Name < secrets[j].Name })

	var items []string
	for _, s := range secrets {
		line := s.Name
		status := ""
		switch {
		case s.OwningService != "":
			status = s.OwningService
		case s.RotationEnabled:
			status = "rotation on"
		case s.PrimaryRegion != "":
			status = s.PrimaryRegion
		}
		if status != "" {
			line += " — " + status
		}
		items = append(items, line)
		if len(items) >= maxListChunk {
			break
		}
	}

	return withFallback(items, "No secrets found"), nil
}

func limitItems(items []string, maxItems int) []string {
	if len(items) <= maxItems {
		return items
	}
	return items[:maxItems]
}

func withFallback(items []string, fallback string) []string {
	if len(items) == 0 {
		return []string{fallback}
	}
	return items
}

func listAWSProfiles() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	cfgPath := filepath.Join(home, ".aws", "config")
	f, err := os.Open(cfgPath)
	if err != nil {
		return nil
	}
	defer f.Close()

	seen := map[string]bool{}
	var profiles []string

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "[") || !strings.HasSuffix(line, "]") {
			continue
		}
		line = strings.TrimPrefix(line, "[")
		line = strings.TrimSuffix(line, "]")
		line = strings.TrimSpace(line)
		// handle "profile name"
		if strings.HasPrefix(line, "profile ") {
			line = strings.TrimPrefix(line, "profile ")
		}
		if line == "" {
			continue
		}
		if !seen[line] {
			seen[line] = true
			profiles = append(profiles, line)
		}
	}
	if err := scanner.Err(); err != nil {
		return profiles
	}
	sort.Strings(profiles)
	return profiles
}
