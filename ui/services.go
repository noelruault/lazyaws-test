package ui

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	awsapp "github.com/noelruault/lazyaws/apps/aws"
)

func loadAccountData(ctx context.Context, client *awsapp.Client) ([]listRow, error) {
	// Refresh identity if missing, through the client so the footer and this tab agree.
	if client.GetAccountID() == "" {
		if err := client.RefreshAccountIdentity(ctx); err != nil {
			return nil, err
		}
	}

	var items []listRow
	if accountID := client.GetAccountID(); accountID != "" {
		items = append(items, listRow{Label: "Account ID: " + accountID})
	}
	if region := client.GetRegion(); region != "" {
		items = append(items, listRow{Label: "Region: " + region})
	}

	return withFallback(items, "No account identity found"), nil
}

func loadEC2Data(ctx context.Context, client *awsapp.Client) ([]listRow, error) {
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

	var items []listRow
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
		items = append(items, listRow{ID: inst.ID, Label: line})
	}

	return withFallback(items, "No instances found"), nil
}

func loadECRData(ctx context.Context, client *awsapp.Client) ([]listRow, error) {
	repos, err := client.ListECRRepositories(ctx)
	if err != nil {
		return nil, err
	}

	sort.Strings(repos)
	var items []listRow
	for _, repo := range repos {
		items = append(items, listRow{ID: repo, Label: repo})
	}
	return withFallback(items, "No repositories found"), nil
}

func loadEKSData(ctx context.Context, client *awsapp.Client) ([]listRow, error) {
	clusters, err := client.ListEKSClusters(ctx)
	if err != nil {
		return nil, err
	}

	sort.Slice(clusters, func(i, j int) bool { return clusters[i].Name < clusters[j].Name })

	var items []listRow
	for _, cluster := range clusters {
		line := fmt.Sprintf("%s (%s)", cluster.Name, cluster.Status)
		if cluster.NodeCount > 0 {
			line += fmt.Sprintf(" nodes:%d", cluster.NodeCount)
		}
		items = append(items, listRow{ID: cluster.Name, Label: line})
	}

	return withFallback(items, "No clusters found"), nil
}

func loadS3Data(ctx context.Context, client *awsapp.Client) ([]listRow, error) {
	buckets, err := client.ListBuckets(ctx)
	if err != nil {
		return nil, err
	}

	sort.Slice(buckets, func(i, j int) bool { return buckets[i].Name < buckets[j].Name })

	var items []listRow
	for _, b := range buckets {
		line := b.Name
		if len(b.CreationDate) >= 10 {
			line += " (" + b.CreationDate[:10] + ")"
		}
		items = append(items, listRow{ID: b.Name, Label: line})
	}

	return withFallback(items, "No buckets found"), nil
}

func loadSecretsData(ctx context.Context, client *awsapp.Client) ([]listRow, error) {
	secrets, err := client.ListSecrets(ctx)
	if err != nil {
		return nil, err
	}

	sort.Slice(secrets, func(i, j int) bool { return secrets[i].Name < secrets[j].Name })

	var items []listRow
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
			line += " | " + status
		}
		items = append(items, listRow{ID: s.Name, Label: line})
	}

	return withFallback(items, "No secrets found"), nil
}

// formatSecretDetail flattens secret metadata into detail lines; the sensitive value is fetched separately on reveal.
func formatSecretDetail(d *awsapp.SecretDetails) []string {
	const timeLayout = "2006-01-02 15:04:05"
	lines := []string{"ARN: " + d.Arn}
	if d.Description != "" {
		lines = append(lines, "Description: "+d.Description)
	}
	if d.CreatedAt != nil {
		lines = append(lines, "Created: "+d.CreatedAt.Format(timeLayout))
	}
	if d.LastChanged != nil {
		lines = append(lines, "Last changed: "+d.LastChanged.Format(timeLayout))
	}
	if d.LastRotated != nil {
		lines = append(lines, "Last rotated: "+d.LastRotated.Format(timeLayout))
	}
	if d.KMSKeyID != "" {
		lines = append(lines, "KMS key: "+d.KMSKeyID)
	}
	if d.RotationEnabled {
		rot := "Rotation: enabled"
		if d.RotationARN != "" {
			rot += " via " + d.RotationARN
		}
		lines = append(lines, rot)
		if d.Rotation != nil {
			if d.Rotation.AutomaticallyAfterDays != nil {
				lines = append(lines, fmt.Sprintf("Rotation interval: every %d days", *d.Rotation.AutomaticallyAfterDays))
			}
			if d.Rotation.ScheduleExpression != nil {
				lines = append(lines, "Rotation schedule: "+*d.Rotation.ScheduleExpression)
			}
		}
		if d.NextRotation != nil {
			lines = append(lines, "Next rotation: "+d.NextRotation.Format(timeLayout))
		}
	} else {
		lines = append(lines, "Rotation: disabled")
	}
	if len(d.Replication) > 0 {
		lines = append(lines, "Replication:")
		for _, r := range d.Replication {
			region := ""
			if r.Region != nil {
				region = *r.Region
			}
			lines = append(lines, fmt.Sprintf("  %s: %s", region, r.Status))
		}
	}
	if len(d.Versions) > 0 {
		lines = append(lines, "Versions:")
		for _, v := range d.Versions {
			entry := "  "
			if v.VersionId != nil {
				entry += *v.VersionId
			}
			if len(v.VersionStages) > 0 {
				entry += " [" + strings.Join(v.VersionStages, ",") + "]"
			}
			if v.CreatedDate != nil {
				entry += " " + v.CreatedDate.Format(timeLayout)
			}
			lines = append(lines, entry)
		}
	}
	return lines
}

func withFallback(items []listRow, fallback string) []listRow {
	if len(items) == 0 {
		return []listRow{{Label: fallback}}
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
