#!/bin/bash

# Gmail Forwarder Deployment Script
# This script helps deploy the Gmail Forwarder application using Helm

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Default values
NAMESPACE="gmail-forwarder"
RELEASE_NAME="gmail-forwarder"
CHART_PATH="./helm/gmail-forwarder"
ENVIRONMENT="development"
DRY_RUN=false
UPGRADE=false

# Function to print colored output
print_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

print_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

print_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

print_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Function to show usage
show_usage() {
    cat << EOF
Usage: $0 [OPTIONS]

Options:
    -n, --namespace NAMESPACE     Kubernetes namespace (default: gmail-forwarder)
    -r, --release RELEASE_NAME    Helm release name (default: gmail-forwarder)
    -e, --environment ENV         Environment (development|testing|production) (default: development)
    -c, --chart-path PATH         Path to Helm chart (default: ./helm/gmail-forwarder)
    -u, --upgrade                 Upgrade existing release
    -d, --dry-run                 Perform a dry run
    -h, --help                    Show this help message

Examples:
    $0                                          # Deploy with default settings
    $0 -e production -n prod                    # Deploy to production environment
    $0 -u -e testing                           # Upgrade testing environment
    $0 -d -e production                        # Dry run for production

EOF
}

# Parse command line arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        -n|--namespace)
            NAMESPACE="$2"
            shift 2
            ;;
        -r|--release)
            RELEASE_NAME="$2"
            shift 2
            ;;
        -e|--environment)
            ENVIRONMENT="$2"
            shift 2
            ;;
        -c|--chart-path)
            CHART_PATH="$2"
            shift 2
            ;;
        -u|--upgrade)
            UPGRADE=true
            shift
            ;;
        -d|--dry-run)
            DRY_RUN=true
            shift
            ;;
        -h|--help)
            show_usage
            exit 0
            ;;
        *)
            print_error "Unknown option: $1"
            show_usage
            exit 1
            ;;
    esac
done

# Validate environment
if [[ ! "$ENVIRONMENT" =~ ^(development|testing|production)$ ]]; then
    print_error "Invalid environment: $ENVIRONMENT. Must be one of: development, testing, production"
    exit 1
fi

# Check if required tools are installed
check_requirements() {
    print_info "Checking requirements..."
    
    if ! command -v helm &> /dev/null; then
        print_error "Helm is not installed. Please install Helm first."
        exit 1
    fi
    
    if ! command -v kubectl &> /dev/null; then
        print_error "kubectl is not installed. Please install kubectl first."
        exit 1
    fi
    
    # Check if kubectl can connect to cluster
    if ! kubectl cluster-info &> /dev/null; then
        print_error "Cannot connect to Kubernetes cluster. Please check your kubeconfig."
        exit 1
    fi
    
    print_success "All requirements satisfied"
}

# Create namespace if it doesn't exist
create_namespace() {
    print_info "Checking namespace: $NAMESPACE"
    
    if ! kubectl get namespace "$NAMESPACE" &> /dev/null; then
        print_info "Creating namespace: $NAMESPACE"
        kubectl create namespace "$NAMESPACE"
        print_success "Namespace created: $NAMESPACE"
    else
        print_info "Namespace already exists: $NAMESPACE"
    fi
}

# Validate Helm chart
validate_chart() {
    print_info "Validating Helm chart..."
    
    if [[ ! -d "$CHART_PATH" ]]; then
        print_error "Chart path does not exist: $CHART_PATH"
        exit 1
    fi
    
    if [[ ! -f "$CHART_PATH/Chart.yaml" ]]; then
        print_error "Chart.yaml not found in: $CHART_PATH"
        exit 1
    fi
    
    # Lint the chart
    if ! helm lint "$CHART_PATH"; then
        print_error "Helm chart validation failed"
        exit 1
    fi
    
    print_success "Helm chart validation passed"
}

# Deploy or upgrade the application
deploy_app() {
    local helm_command="install"
    local action="Installing"
    
    if [[ "$UPGRADE" == "true" ]]; then
        helm_command="upgrade"
        action="Upgrading"
    fi
    
    print_info "$action Gmail Forwarder..."
    
    local helm_args=(
        "$helm_command"
        "$RELEASE_NAME"
        "$CHART_PATH"
        "--namespace" "$NAMESPACE"
        "--set" "environment=$ENVIRONMENT"
        "--wait"
        "--timeout" "10m"
    )
    
    if [[ "$DRY_RUN" == "true" ]]; then
        helm_args+=("--dry-run")
        print_warning "Performing dry run..."
    fi
    
    if [[ "$UPGRADE" == "true" ]]; then
        helm_args+=("--install")
    fi
    
    # Add environment-specific values file if it exists
    local values_file="$CHART_PATH/values-$ENVIRONMENT.yaml"
    if [[ -f "$values_file" ]]; then
        helm_args+=("--values" "$values_file")
        print_info "Using environment-specific values: $values_file"
    fi
    
    if helm "${helm_args[@]}"; then
        if [[ "$DRY_RUN" != "true" ]]; then
            print_success "$action completed successfully!"
        else
            print_success "Dry run completed successfully!"
        fi
    else
        print_error "$action failed!"
        exit 1
    fi
}

# Show deployment status
show_status() {
    if [[ "$DRY_RUN" == "true" ]]; then
        return
    fi
    
    print_info "Checking deployment status..."
    
    # Show Helm release status
    helm status "$RELEASE_NAME" --namespace "$NAMESPACE"
    
    # Show pods status
    print_info "Pod status:"
    kubectl get pods -n "$NAMESPACE" -l "app.kubernetes.io/instance=$RELEASE_NAME"
    
    # Show services
    print_info "Service status:"
    kubectl get services -n "$NAMESPACE" -l "app.kubernetes.io/instance=$RELEASE_NAME"
}

# Main execution
main() {
    print_info "Starting Gmail Forwarder deployment..."
    print_info "Environment: $ENVIRONMENT"
    print_info "Namespace: $NAMESPACE"
    print_info "Release: $RELEASE_NAME"
    print_info "Chart: $CHART_PATH"
    
    check_requirements
    validate_chart
    
    if [[ "$DRY_RUN" != "true" ]]; then
        create_namespace
    fi
    
    deploy_app
    show_status
    
    if [[ "$DRY_RUN" != "true" ]]; then
        print_success "Deployment completed! 🎉"
        print_info "You can check the application status with:"
        print_info "  kubectl get all -n $NAMESPACE"
        print_info "  helm status $RELEASE_NAME -n $NAMESPACE"
    fi
}

# Run main function
main