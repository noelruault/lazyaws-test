package aws

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	sdkaws "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	logTypes "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecsTypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// ECSCluster represents a simplified ECS cluster summary.
type ECSCluster struct {
	Name                     string
	Arn                      string
	Status                   string
	RunningTasksCount        int32
	PendingTasksCount        int32
	ActiveServicesCount      int32
	RegisteredContainerCount int32
}

// ECSDeployment captures deployment summary for a service.
type ECSDeployment struct {
	Status  string
	Desired int32
	Running int32
	Pending int32
	Created *time.Time
}

// ECSEvent is a recent service event.
type ECSEvent struct {
	Message string
	When    *time.Time
}

// ECSService represents a service with health and deployment data.
type ECSService struct {
	Name                       string
	Arn                        string
	Status                     string
	TaskDefinition             string
	Cluster                    string
	Region                     string
	CreatedAt                  *time.Time
	LaunchType                 string
	DesiredCount               int32
	RunningCount               int32
	PendingCount               int32
	HealthCheckGracePeriodSecs int32
	Deployments                []ECSDeployment
	Events                     []ECSEvent
	LoadBalancers              []ECSLoadBalancer
	ConsoleURL                 string
}

// ECSPortMapping captures container port mappings.
type ECSPortMapping struct {
	ContainerPort int32
	HostPort      int32
	Protocol      string
}

// ECSContainer captures container-level status.
type ECSContainer struct {
	Name         string
	LastStatus   string
	HealthStatus string
	ImageURI     string
	ImageDigest  string
	RuntimeID    string
	CPU          float64
	MemoryHardMB int32
	MemorySoftMB int32
	PrivateIPs   []string
	Ports        []ECSPortMapping
}

// ECSAttachment captures network attachment info.
type ECSAttachment struct {
	Type    string
	Details map[string]string
}

// ECSTask represents a task with configuration/health.
type ECSTask struct {
	Arn              string
	ID               string
	Status           string
	Health           string
	CPU              string
	Memory           string
	TaskDefinition   string
	LaunchType       string
	AvailabilityZone string
	CreatedAt        *time.Time
	StartedAt        *time.Time
	Containers       []ECSContainer
	Attachments      []ECSAttachment
	ConsoleURL       string
	Config           ECSTaskConfig
}

// ECSLogEvent captures a single log line.
type ECSLogEvent struct {
	Timestamp time.Time
	Message   string
}

// ECSLogStream groups logs for one container.
type ECSLogStream struct {
	Container string
	LogGroup  string
	LogStream string
	Events    []ECSLogEvent
}

// ECSTaskConfig captures task-level configuration details.
type ECSTaskConfig struct {
	OperatingSystem   string
	Architecture      string
	CPU               string
	Memory            string
	PlatformVersion   string
	TaskExecutionRole string
	TaskRole          string
	FaultInjection    string
	ECSExec           string
	CapacityProvider  string
	LaunchType        string
	TaskDefinition    string
	TaskGroup         string
	ServiceName       string
	ENIID             string
	NetworkMode       string
	SubnetID          string
	PublicIP          string
	PrivateIP         string
	MACAddress        string
}

// ECSLoadBalancer captures a service LB mapping.
type ECSLoadBalancer struct {
	Type             string
	Name             string
	ContainerMapping string
	Listener         string
	TargetGroup      string
}

// ECSClusterData aggregates multiple ECS sections for a cluster.
type ECSClusterData struct {
	Services []ECSService
	Tasks    []ECSTask
	// Infrastructure []string
	// Metrics        []string
	// Scheduled      []string
	// Configuration  []string
	// EventHistory   []string
	Tags map[string]string
}

// ListECSClusters returns ECS cluster summaries (name, status, counts).
func (c *Client) ListECSClusters(ctx context.Context) ([]ECSCluster, error) {
	if c.ECS == nil {
		return nil, fmt.Errorf("ECS client not initialized")
	}

	// Ensure we have a reasonable timeout
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}

	var clusters []ECSCluster
	var nextToken *string
	for {
		out, err := c.ECS.ListClusters(ctx, &ecs.ListClustersInput{
			NextToken: nextToken,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to list ECS clusters: %w", err)
		}
		if len(out.ClusterArns) == 0 {
			break
		}

		// Describe clusters to get names/status/counters
		descOut, err := c.ECS.DescribeClusters(ctx, &ecs.DescribeClustersInput{
			Clusters: out.ClusterArns,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to describe ECS clusters: %w", err)
		}

		for _, cl := range descOut.Clusters {
			cluster := ECSCluster{
				Name:   getString(cl.ClusterName),
				Arn:    getString(cl.ClusterArn),
				Status: getString(cl.Status),
			}
			cluster.RunningTasksCount = cl.RunningTasksCount
			cluster.PendingTasksCount = cl.PendingTasksCount
			cluster.ActiveServicesCount = cl.ActiveServicesCount
			cluster.RegisteredContainerCount = cl.RegisteredContainerInstancesCount
			clusters = append(clusters, cluster)
		}

		if out.NextToken == nil {
			break
		}
		nextToken = out.NextToken
	}

	return clusters, nil
}

// ListECSServices returns ECS services for a cluster with health metadata.
func (c *Client) ListECSServices(ctx context.Context, clusterName string) ([]ECSService, error) {
	if c.ECS == nil {
		return nil, fmt.Errorf("ECS client not initialized")
	}

	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
	}

	var services []ECSService
	var nextToken *string
	for {
		listOut, err := c.ECS.ListServices(ctx, &ecs.ListServicesInput{
			Cluster:   &clusterName,
			NextToken: nextToken,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to list ECS services: %w", err)
		}
		if len(listOut.ServiceArns) == 0 {
			break
		}

		descOut, err := c.ECS.DescribeServices(ctx, &ecs.DescribeServicesInput{
			Cluster:  &clusterName,
			Services: listOut.ServiceArns,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to describe ECS services: %w", err)
		}

		for _, svc := range descOut.Services {
			service := ECSService{
				Name:                       getString(svc.ServiceName),
				Arn:                        getString(svc.ServiceArn),
				Status:                     getString(svc.Status),
				TaskDefinition:             getString(svc.TaskDefinition),
				Cluster:                    clusterName,
				Region:                     c.Region,
				CreatedAt:                  svc.CreatedAt,
				DesiredCount:               svc.DesiredCount,
				RunningCount:               svc.RunningCount,
				PendingCount:               svc.PendingCount,
				LaunchType:                 string(svc.LaunchType),
				HealthCheckGracePeriodSecs: getInt32Value(svc.HealthCheckGracePeriodSeconds),
			}

			// Deployments
			for _, dep := range svc.Deployments {
				service.Deployments = append(service.Deployments, ECSDeployment{
					Status:  getString(dep.Status),
					Desired: dep.DesiredCount,
					Running: dep.RunningCount,
					Pending: dep.PendingCount,
					Created: dep.CreatedAt,
				})
			}

			// Load balancers
			for _, lb := range svc.LoadBalancers {
				service.LoadBalancers = append(service.LoadBalancers, ECSLoadBalancer{
					Type:             inferLBType(lb),
					Name:             extractLBName(lb),
					ContainerMapping: fmt.Sprintf("%s:%d", getString(lb.ContainerName), getInt32Value(lb.ContainerPort)),
					Listener:         "", // not available without elbv2 call
					TargetGroup:      extractTargetGroup(lb),
				})
			}

			// Console URL
			if c.AccountID != "" && c.Region != "" {
				service.ConsoleURL = fmt.Sprintf("https://%s.console.aws.amazon.com/ecs/v2/clusters/%s/services/%s/health?region=%s", c.Region, clusterName, service.Name, c.Region)
			}

			// Events (cap to most recent 5)
			events := svc.Events
			if len(events) > 5 {
				events = events[:5]
			}
			for _, ev := range events {
				service.Events = append(service.Events, ECSEvent{
					Message: getString(ev.Message),
					When:    ev.CreatedAt,
				})
			}

			services = append(services, service)
		}

		if listOut.NextToken == nil {
			break
		}
		nextToken = listOut.NextToken
	}

	return services, nil
}

// ListECSTasks returns tasks for a service with useful configuration details.
func (c *Client) ListECSTasks(ctx context.Context, clusterName, serviceName string) ([]ECSTask, error) {
	if c.ECS == nil {
		return nil, fmt.Errorf("ECS client not initialized")
	}

	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
	}

	listOut, err := c.ECS.ListTasks(ctx, &ecs.ListTasksInput{
		Cluster:     &clusterName,
		ServiceName: &serviceName,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list ECS tasks: %w", err)
	}
	if len(listOut.TaskArns) == 0 {
		return nil, nil
	}

	descOut, err := c.ECS.DescribeTasks(ctx, &ecs.DescribeTasksInput{
		Cluster: &clusterName,
		Tasks:   listOut.TaskArns,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to describe ECS tasks: %w", err)
	}

	// Cache task definitions to avoid repeated calls.
	taskDefs := make(map[string]*ecsTypes.TaskDefinition)
	getTaskDef := func(arn string) (*ecsTypes.TaskDefinition, error) {
		if td, ok := taskDefs[arn]; ok {
			return td, nil
		}
		out, err := c.ECS.DescribeTaskDefinition(ctx, &ecs.DescribeTaskDefinitionInput{
			TaskDefinition: sdkaws.String(arn),
		})
		if err != nil {
			return nil, err
		}
		taskDefs[arn] = out.TaskDefinition
		return out.TaskDefinition, nil
	}

	var tasks []ECSTask
	for _, t := range descOut.Tasks {
		task := ECSTask{
			Arn:              getString(t.TaskArn),
			ID:               extractTaskID(getString(t.TaskArn)),
			Status:           getString(t.LastStatus),
			Health:           string(t.HealthStatus),
			CPU:              getString(t.Cpu),
			Memory:           getString(t.Memory),
			TaskDefinition:   getString(t.TaskDefinitionArn),
			LaunchType:       string(t.LaunchType),
			AvailabilityZone: getString(t.AvailabilityZone),
			CreatedAt:        t.CreatedAt,
			StartedAt:        t.StartedAt,
		}

		if c.Region != "" && c.AccountID != "" {
			task.ConsoleURL = fmt.Sprintf("https://%s.console.aws.amazon.com/ecs/v2/clusters/%s/tasks/%s/configuration?region=%s", c.Region, clusterName, task.ID, c.Region)
		}

		tdArn := getString(t.TaskDefinitionArn)
		td, tdErr := getTaskDef(tdArn)
		if tdErr == nil && td != nil {
			cdByName := map[string]ecsTypes.ContainerDefinition{}
			for _, cd := range td.ContainerDefinitions {
				cdByName[getString(cd.Name)] = cd
			}

			var osFam, arch string
			if td.RuntimePlatform != nil {
				osFam = string(td.RuntimePlatform.OperatingSystemFamily)
				arch = string(td.RuntimePlatform.CpuArchitecture)
			}

			task.Config = ECSTaskConfig{
				OperatingSystem:   osFam,
				Architecture:      arch,
				CPU:               formatCPUString(getString(td.Cpu)),
				Memory:            formatMemoryString(getString(td.Memory)),
				PlatformVersion:   getString(t.PlatformVersion),
				TaskExecutionRole: trimRoleName(getString(td.ExecutionRoleArn)),
				TaskRole:          trimRoleName(getString(td.TaskRoleArn)),
				FaultInjection:    "-",
				ECSExec:           formatBoolValue(t.EnableExecuteCommand),
				CapacityProvider:  getString(t.CapacityProviderName),
				LaunchType:        string(t.LaunchType),
				TaskDefinition:    tdArn,
				TaskGroup:         getString(t.Group),
				ServiceName:       serviceName,
				NetworkMode:       string(td.NetworkMode),
			}

			// Network details from attachments.
			for _, att := range t.Attachments {
				for _, d := range att.Details {
					switch getString(d.Name) {
					case "networkInterfaceId":
						task.Config.ENIID = getString(d.Value)
					case "subnetId":
						task.Config.SubnetID = getString(d.Value)
					case "privateIPv4Address":
						task.Config.PrivateIP = getString(d.Value)
					case "publicIPv4Address":
						task.Config.PublicIP = getString(d.Value)
					case "macAddress":
						task.Config.MACAddress = getString(d.Value)
					}
				}
			}

			// Containers with definition data.
			for _, ctn := range t.Containers {
				container := ECSContainer{
					Name:         getString(ctn.Name),
					LastStatus:   getString(ctn.LastStatus),
					HealthStatus: string(ctn.HealthStatus),
					ImageURI:     getString(ctn.Image),
					ImageDigest:  getString(ctn.ImageDigest),
					RuntimeID:    getString(ctn.RuntimeId),
				}
				if cd, ok := cdByName[getString(ctn.Name)]; ok {
					if cd.Cpu > 0 {
						container.CPU = float64(cd.Cpu) / 1024.0
					}
					container.MemoryHardMB = getInt32Value(cd.Memory)
					container.MemorySoftMB = getInt32Value(cd.MemoryReservation)
				}
				for _, binding := range ctn.NetworkBindings {
					container.Ports = append(container.Ports, ECSPortMapping{
						ContainerPort: getInt32Value(binding.ContainerPort),
						HostPort:      getInt32Value(binding.HostPort),
						Protocol:      string(binding.Protocol),
					})
				}
				for _, iface := range ctn.NetworkInterfaces {
					if iface.PrivateIpv4Address != nil {
						container.PrivateIPs = append(container.PrivateIPs, *iface.PrivateIpv4Address)
					}
				}
				task.Containers = append(task.Containers, container)
			}
		} else {
			// Fallback containers without task definition metadata.
			for _, ctn := range t.Containers {
				container := ECSContainer{
					Name:         getString(ctn.Name),
					LastStatus:   getString(ctn.LastStatus),
					HealthStatus: string(ctn.HealthStatus),
					ImageURI:     getString(ctn.Image),
					ImageDigest:  getString(ctn.ImageDigest),
					RuntimeID:    getString(ctn.RuntimeId),
				}
				for _, binding := range ctn.NetworkBindings {
					container.Ports = append(container.Ports, ECSPortMapping{
						ContainerPort: getInt32Value(binding.ContainerPort),
						HostPort:      getInt32Value(binding.HostPort),
						Protocol:      string(binding.Protocol),
					})
				}
				for _, iface := range ctn.NetworkInterfaces {
					if iface.PrivateIpv4Address != nil {
						container.PrivateIPs = append(container.PrivateIPs, *iface.PrivateIpv4Address)
					}
				}
				task.Containers = append(task.Containers, container)
			}
		}

		// Attachments for network details
		for _, att := range t.Attachments {
			details := make(map[string]string)
			for _, d := range att.Details {
				if d.Name != nil && d.Value != nil {
					details[*d.Name] = *d.Value
				}
			}
			task.Attachments = append(task.Attachments, ECSAttachment{
				Type:    getString(att.Type),
				Details: details,
			})
		}

		tasks = append(tasks, task)
	}

	return tasks, nil
}

// GetECSTaskLogs fetches CloudWatch logs for a task (per container) if configured.
func (c *Client) GetECSTaskLogs(ctx context.Context, clusterName, taskArn string, limit int32) ([]ECSLogStream, error) {
	if c.ECS == nil || c.CloudWatch == nil {
		return nil, fmt.Errorf("ECS or CloudWatchLogs client not initialized")
	}

	if limit <= 0 {
		limit = 50
	}

	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
	}

	taskID := extractTaskID(taskArn)

	// Describe the task to get the task definition
	taskDesc, err := c.ECS.DescribeTasks(ctx, &ecs.DescribeTasksInput{
		Cluster: &clusterName,
		Tasks:   []string{taskArn},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to describe ECS task for logs: %w", err)
	}
	if len(taskDesc.Tasks) == 0 {
		return nil, fmt.Errorf("task not found")
	}
	task := taskDesc.Tasks[0]

	// Describe task definition to find log configuration
	tdOut, err := c.ECS.DescribeTaskDefinition(ctx, &ecs.DescribeTaskDefinitionInput{
		TaskDefinition: task.TaskDefinitionArn,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to describe task definition for logs: %w", err)
	}

	var streams []ECSLogStream
	for _, cd := range tdOut.TaskDefinition.ContainerDefinitions {
		if cd.LogConfiguration == nil || cd.LogConfiguration.LogDriver != ecsTypes.LogDriverAwslogs {
			continue
		}
		opts := cd.LogConfiguration.Options
		logGroup := opts["awslogs-group"]
		streamPrefix := opts["awslogs-stream-prefix"]
		if logGroup == "" || streamPrefix == "" {
			continue
		}
		logStream := fmt.Sprintf("%s/%s/%s", streamPrefix, getString(cd.Name), taskID)

		events, err := c.fetchLogEvents(ctx, logGroup, logStream, limit)
		if err != nil {
			// If specific stream missing, try the most recent stream in group
			if streamsList, derr := c.findRecentLogStream(ctx, logGroup); derr == nil && streamsList != "" {
				if ev, ferr := c.fetchLogEvents(ctx, logGroup, streamsList, limit); ferr == nil {
					events = ev
					logStream = streamsList
				}
			}
		}

		streams = append(streams, ECSLogStream{
			Container: getString(cd.Name),
			LogGroup:  logGroup,
			LogStream: logStream,
			Events:    events,
		})
	}

	return streams, nil
}

// LoadECSClusterData loads multiple sections for a cluster (best-effort, lightweight).
func (c *Client) LoadECSClusterData(ctx context.Context, clusterName string) (*ECSClusterData, error) {
	if c.ECS == nil {
		return nil, fmt.Errorf("ECS client not initialized")
	}

	data := &ECSClusterData{
		Tags: map[string]string{},
	}

	// Services (limited)
	services, err := c.ListECSServices(ctx, clusterName)
	if err == nil {
		if len(services) > 15 {
			services = services[:15]
		}
		data.Services = services
	}

	// Tasks (for first service if available)
	if len(data.Services) > 0 {
		tasks, err := c.ListECSTasks(ctx, clusterName, data.Services[0].Name)
		if err == nil {
			if len(tasks) > 20 {
				tasks = tasks[:20]
			}
			data.Tasks = tasks
		}
	}

	// Infrastructure (container instances summary)
	// if infra, err := c.listContainerInstancesSummary(ctx, clusterName); err == nil {
	// 	data.Infrastructure = infra
	// }

	// Tags (best-effort via resourcegroupstaggingapi if available)
	if tags, err := c.listClusterTags(ctx, clusterName); err == nil {
		data.Tags = tags
	}

	// Placeholders for sections not yet implemented
	// if len(data.Metrics) == 0 {
	// 	data.Metrics = []string{"Metrics: not collected in this preview"}
	// }
	// if len(data.Scheduled) == 0 {
	// 	data.Scheduled = []string{"Scheduled tasks: not collected in this preview"}
	// }
	// if len(data.Configuration) == 0 {
	// 	data.Configuration = []string{"Configuration: not collected in this preview"}
	// }
	// if len(data.EventHistory) == 0 {
	// 	data.EventHistory = []string{"Event history: not collected in this preview"}
	// }

	return data, nil
}

func (c *Client) listContainerInstancesSummary(ctx context.Context, clusterName string) ([]string, error) {
	if c.ECS == nil {
		return nil, fmt.Errorf("ECS client not initialized")
	}
	out, err := c.ECS.ListContainerInstances(ctx, &ecs.ListContainerInstancesInput{
		Cluster: &clusterName,
	})
	if err != nil || len(out.ContainerInstanceArns) == 0 {
		return nil, err
	}
	desc, err := c.ECS.DescribeContainerInstances(ctx, &ecs.DescribeContainerInstancesInput{
		Cluster:            &clusterName,
		ContainerInstances: out.ContainerInstanceArns,
	})
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, ci := range desc.ContainerInstances {
		status := getString(ci.Status)
		ec2ID := getString(ci.Ec2InstanceId)
		line := fmt.Sprintf("%s (%s) running:%d pending:%d", ec2ID, status, ci.RunningTasksCount, ci.PendingTasksCount)
		lines = append(lines, line)
	}
	return lines, nil
}

func (c *Client) listClusterTags(ctx context.Context, clusterName string) (map[string]string, error) {
	if c.ECS == nil {
		return nil, fmt.Errorf("ECS client not initialized")
	}
	out, err := c.ECS.DescribeClusters(ctx, &ecs.DescribeClustersInput{
		Clusters: []string{clusterName},
		Include:  []ecsTypes.ClusterField{ecsTypes.ClusterFieldTags},
	})
	if err != nil {
		return nil, err
	}
	if len(out.Clusters) == 0 {
		return map[string]string{}, nil
	}
	tags := map[string]string{}
	for _, t := range out.Clusters[0].Tags {
		if t.Key != nil && t.Value != nil {
			tags[*t.Key] = *t.Value
		}
	}
	return tags, nil
}

func (c *Client) fetchLogEvents(ctx context.Context, group, stream string, limit int32) ([]ECSLogEvent, error) {
	out, err := c.CloudWatchLogs.GetLogEvents(ctx, &cloudwatchlogs.GetLogEventsInput{
		LogGroupName:  &group,
		LogStreamName: &stream,
		Limit:         &limit,
		StartFromHead: sdkaws.Bool(false),
	})
	if err != nil {
		return nil, err
	}

	var events []ECSLogEvent
	for _, ev := range out.Events {
		if ev.Timestamp == nil || ev.Message == nil {
			continue
		}
		events = append(events, ECSLogEvent{
			Timestamp: time.UnixMilli(*ev.Timestamp),
			Message:   *ev.Message,
		})
	}
	return events, nil
}

func (c *Client) findRecentLogStream(ctx context.Context, group string) (string, error) {
	out, err := c.CloudWatchLogs.DescribeLogStreams(ctx, &cloudwatchlogs.DescribeLogStreamsInput{
		LogGroupName:        &group,
		OrderBy:             logTypes.OrderByLastEventTime,
		Descending:          sdkaws.Bool(true),
		Limit:               getInt32Ptr(5),
		LogStreamNamePrefix: nil,
	})
	if err != nil {
		return "", err
	}
	if len(out.LogStreams) == 0 || out.LogStreams[0].LogStreamName == nil {
		return "", fmt.Errorf("no log streams")
	}
	return *out.LogStreams[0].LogStreamName, nil
}

// extractTaskID returns the final segment of a task ARN.
func extractTaskID(taskArn string) string {
	parts := strings.Split(taskArn, "/")
	if len(parts) == 0 {
		return taskArn
	}
	return parts[len(parts)-1]
}

func trimRoleName(arn string) string {
	if arn == "" {
		return ""
	}
	parts := strings.Split(arn, "/")
	return parts[len(parts)-1]
}

func formatBoolValue(v bool) string {
	if v {
		return "Enabled"
	}
	return "Disabled"
}

func formatCPUString(raw string) string {
	if raw == "" {
		return ""
	}
	// AWS uses CPU units where 1024 == 1 vCPU.
	val, err := strconv.Atoi(raw)
	if err != nil {
		return raw
	}
	return fmt.Sprintf("%.3f vCPU", float64(val)/1024.0)
}

func formatMemoryString(raw string) string {
	if raw == "" {
		return ""
	}
	val, err := strconv.Atoi(raw)
	if err != nil || val == 0 {
		return raw
	}
	gb := float64(val) / 1024.0
	return fmt.Sprintf("%.3f GB", gb)
}

func getInt32Value(v *int32) int32 {
	if v == nil {
		return 0
	}
	return *v
}

func extractTargetGroup(lb ecsTypes.LoadBalancer) string {
	if lb.TargetGroupArn != nil {
		parts := strings.Split(*lb.TargetGroupArn, "/")
		if len(parts) > 0 {
			return parts[len(parts)-1]
		}
	}
	return getString(lb.TargetGroupArn)
}

func extractLBName(lb ecsTypes.LoadBalancer) string {
	if lb.LoadBalancerName != nil {
		return *lb.LoadBalancerName
	}
	return extractTargetGroup(lb)
}

func inferLBType(lb ecsTypes.LoadBalancer) string {
	// best-effort without extra API calls
	if lb.LoadBalancerName != nil && strings.Contains(strings.ToLower(*lb.LoadBalancerName), "nlb") {
		return "Network Load Balancer"
	}
	return "Load Balancer"
}
