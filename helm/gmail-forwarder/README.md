# Gmail Forwarder Helm Chart

This Helm chart deploys the Gmail Forwarder application on a Kubernetes cluster.

## Prerequisites

- Kubernetes 1.19+
- Helm 3.2.0+
- PostgreSQL database (external or in-cluster)
- Gmail API credentials
- SMTP server configuration

## Installation

### Quick Start

1. Clone the repository:
```bash
git clone <repository-url>
cd gmail-forwarder-backend
```

2. Install the chart with default values:
```bash
helm install gmail-forwarder ./helm/gmail-forwarder
```

### Environment-Specific Deployment

Use the provided deployment script for easier management:

```bash
# Development environment
./scripts/deploy.sh -e development

# Testing environment
./scripts/deploy.sh -e testing -n gmail-forwarder-test

# Production environment
./scripts/deploy.sh -e production -n gmail-forwarder-prod
```

### Manual Installation

#### Development
```bash
helm install gmail-forwarder ./helm/gmail-forwarder \
  --values ./helm/gmail-forwarder/values-development.yaml \
  --namespace gmail-forwarder-dev \
  --create-namespace
```

#### Testing
```bash
helm install gmail-forwarder ./helm/gmail-forwarder \
  --values ./helm/gmail-forwarder/values-testing.yaml \
  --namespace gmail-forwarder-test \
  --create-namespace
```

#### Production
```bash
helm install gmail-forwarder ./helm/gmail-forwarder \
  --values ./helm/gmail-forwarder/values-production.yaml \
  --namespace gmail-forwarder-prod \
  --create-namespace
```

## Configuration

### Required Secrets

Before deploying, you must configure the following secrets:

```yaml
secrets:
  databasePassword: "your-database-password"
  gmailClientId: "your-gmail-client-id"
  gmailClientSecret: "your-gmail-client-secret"
  smtpUsername: "your-smtp-username"
  smtpPassword: "your-smtp-password"
  jwtSecret: "your-jwt-secret"
```

### Database Configuration

```yaml
config:
  database:
    host: "postgres.example.com"
    port: 5432
    name: "gmail_forwarder"
    user: "gmail_forwarder"
```

### Gmail API Configuration

```yaml
config:
  gmail:
    redirectUrl: "https://your-domain.com/auth/callback"
```

### SMTP Configuration

```yaml
config:
  smtp:
    host: "smtp.example.com"
    port: 587
```

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| `replicaCount` | int | `1` | Number of replicas |
| `image.repository` | string | `"gmail-forwarder"` | Image repository |
| `image.pullPolicy` | string | `"IfNotPresent"` | Image pull policy |
| `image.tag` | string | `""` | Image tag (defaults to chart appVersion) |
| `service.type` | string | `"ClusterIP"` | Service type |
| `service.port` | int | `80` | Service port |
| `ingress.enabled` | bool | `false` | Enable ingress |
| `resources` | object | `{}` | Resource limits and requests |
| `autoscaling.enabled` | bool | `false` | Enable horizontal pod autoscaler |
| `metrics.enabled` | bool | `true` | Enable metrics endpoint |
| `healthCheck.enabled` | bool | `true` | Enable health checks |

## Monitoring

The chart includes Prometheus metrics support:

- Metrics are exposed on `/metrics` endpoint
- ServiceMonitor can be enabled for Prometheus Operator
- Custom metrics include API requests, email forwarding, and system metrics

### Enable ServiceMonitor

```yaml
metrics:
  enabled: true
  serviceMonitor:
    enabled: true
    interval: "30s"
    labels:
      monitoring: "prometheus"
```

## Security

### Pod Security Context

The chart runs with non-root user by default:

```yaml
securityContext:
  allowPrivilegeEscalation: false
  runAsNonRoot: true
  runAsUser: 1001
  capabilities:
    drop:
      - ALL
```

### Network Policies

Consider implementing network policies to restrict traffic:

```yaml
# Example network policy (not included in chart)
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: gmail-forwarder-netpol
spec:
  podSelector:
    matchLabels:
      app.kubernetes.io/name: gmail-forwarder
  policyTypes:
  - Ingress
  - Egress
  ingress:
  - from:
    - namespaceSelector:
        matchLabels:
          name: ingress-nginx
    ports:
    - protocol: TCP
      port: 8080
```

## Upgrading

### Using the deployment script
```bash
./scripts/deploy.sh -u -e production
```

### Manual upgrade
```bash
helm upgrade gmail-forwarder ./helm/gmail-forwarder \
  --values ./helm/gmail-forwarder/values-production.yaml \
  --namespace gmail-forwarder-prod
```

## Uninstalling

```bash
helm uninstall gmail-forwarder --namespace gmail-forwarder-prod
```

## Troubleshooting

### Check pod status
```bash
kubectl get pods -n gmail-forwarder-prod
kubectl describe pod <pod-name> -n gmail-forwarder-prod
```

### Check logs
```bash
kubectl logs -f deployment/gmail-forwarder -n gmail-forwarder-prod
```

### Check configuration
```bash
kubectl get configmap gmail-forwarder-config -o yaml -n gmail-forwarder-prod
kubectl get secret gmail-forwarder-secret -o yaml -n gmail-forwarder-prod
```

### Health check
```bash
kubectl port-forward svc/gmail-forwarder 8080:80 -n gmail-forwarder-prod
curl http://localhost:8080/health
```

### Metrics
```bash
kubectl port-forward svc/gmail-forwarder 8080:80 -n gmail-forwarder-prod
curl http://localhost:8080/metrics
```

## Development

### Local Development with Minikube

1. Start Minikube:
```bash
minikube start
```

2. Build and load image:
```bash
docker build -t gmail-forwarder:dev .
minikube image load gmail-forwarder:dev
```

3. Deploy:
```bash
./scripts/deploy.sh -e development
```

4. Access the application:
```bash
minikube service gmail-forwarder --namespace gmail-forwarder
```

### Testing the Chart

```bash
# Lint the chart
helm lint ./helm/gmail-forwarder

# Dry run
helm install gmail-forwarder ./helm/gmail-forwarder --dry-run --debug

# Template rendering
helm template gmail-forwarder ./helm/gmail-forwarder
```

## Contributing

1. Make changes to the chart
2. Update the version in `Chart.yaml`
3. Test the changes
4. Submit a pull request

## License

This project is licensed under the MIT License.