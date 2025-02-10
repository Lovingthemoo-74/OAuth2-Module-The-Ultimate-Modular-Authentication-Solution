#!/bin/bash

# Blue-Green Deployment Script for OAuth2 Module

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

# Configuration
NAMESPACE="oauth2"
APP_NAME="oauth2-server"
DEPLOYMENT_CONFIG="oauth2-deployment-config"
SMOKE_TEST_TIMEOUT=300
ROLLBACK_WAIT=60

# Get current active deployment color
get_active_color() {
    kubectl get configmap ${DEPLOYMENT_CONFIG} -n ${NAMESPACE} -o jsonpath='{.data.deployment\.json}' | \
        jq -r '.active'
}

# Get target deployment color
get_target_color() {
    local active=$1
    if [ "$active" == "blue" ]; then
        echo "green"
    else
        echo "blue"
    fi
}

# Update deployment image
update_deployment() {
    local color=$1
    local version=$2
    
    echo -e "${YELLOW}Updating ${color} deployment to version ${version}...${NC}"
    
    kubectl set image deployment/${APP_NAME}-${color} \
        ${APP_NAME}=company/oauth2-module:${version} \
        -n ${NAMESPACE}
    
    # Wait for rollout
    kubectl rollout status deployment/${APP_NAME}-${color} -n ${NAMESPACE}
}

# Run smoke tests
run_smoke_tests() {
    echo -e "${YELLOW}Running smoke tests...${NC}"
    
    # Create smoke test job
    kubectl create job --from=cronjob/${APP_NAME}-smoke-test \
        ${APP_NAME}-smoke-test-$(date +%s) \
        -n ${NAMESPACE}
    
    # Wait for completion
    local start_time=$(date +%s)
    while true; do
        local status=$(kubectl get jobs -n ${NAMESPACE} \
            -l job-name=${APP_NAME}-smoke-test \
            -o jsonpath='{.status.succeeded}')
        
        if [ "$status" == "1" ]; then
            echo -e "${GREEN}Smoke tests passed${NC}"
            return 0
        fi
        
        local current_time=$(date +%s)
        if [ $((current_time - start_time)) -gt ${SMOKE_TEST_TIMEOUT} ]; then
            echo -e "${RED}Smoke tests timed out${NC}"
            return 1
        fi
        
        sleep 5
    done
}

# Switch traffic
switch_traffic() {
    local target=$1
    
    echo -e "${YELLOW}Switching traffic to ${target} deployment...${NC}"
    
    # Update service selector
    kubectl patch service ${APP_NAME} -n ${NAMESPACE} -p \
        "{\"spec\":{\"selector\":{\"deployment\":\"${target}\"}}}"
    
    # Update deployment config
    local previous=$(get_active_color)
    local timestamp=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
    local config="{\"active\":\"${target}\",\"previous\":\"${previous}\",\"lastSwitch\":\"${timestamp}\"}"
    
    kubectl patch configmap ${DEPLOYMENT_CONFIG} -n ${NAMESPACE} --type=merge \
        -p "{\"data\":{\"deployment.json\":\"${config}\"}}"
}

# Rollback deployment
rollback() {
    local previous=$1
    
    echo -e "${RED}Rolling back to ${previous} deployment...${NC}"
    
    # Switch back to previous deployment
    switch_traffic ${previous}
    
    # Wait for traffic to drain
    echo -e "${YELLOW}Waiting ${ROLLBACK_WAIT} seconds for traffic to drain...${NC}"
    sleep ${ROLLBACK_WAIT}
    
    exit 1
}

# Main deployment process
main() {
    if [ -z "$1" ]; then
        echo "Usage: $0 <version>"
        exit 1
    fi
    
    local version=$1
    local active_color=$(get_active_color)
    local target_color=$(get_target_color ${active_color})
    
    echo -e "${GREEN}Starting blue-green deployment${NC}"
    echo -e "Current active: ${active_color}"
    echo -e "Target: ${target_color}"
    echo -e "Version: ${version}"
    
    # Update target deployment
    update_deployment ${target_color} ${version}
    
    # Run smoke tests
    if ! run_smoke_tests; then
        echo -e "${RED}Smoke tests failed${NC}"
        rollback ${active_color}
    fi
    
    # Switch traffic
    switch_traffic ${target_color}
    
    # Monitor for errors
    echo -e "${YELLOW}Monitoring deployment for ${ROLLBACK_WAIT} seconds...${NC}"
    sleep ${ROLLBACK_WAIT}
    
    # Check error rate
    local error_rate
    error_rate=$(kubectl exec -n ${NAMESPACE} \
        deploy/${APP_NAME}-${target_color} \
        -- curl -s localhost:9090/metrics | \
        grep 'http_requests_total.*status="5.."' | \
        awk '{print $2}')
    
    if [ "$(echo "${error_rate} > 0.01" | bc -l)" -eq 1 ]; then
        echo -e "${RED}Error rate too high${NC}"
        rollback ${active_color}
    fi
    
    echo -e "${GREEN}Deployment successful!${NC}"
    
    # Cleanup
    echo -e "${YELLOW}Cleaning up smoke test jobs...${NC}"
    kubectl delete jobs -n ${NAMESPACE} -l job-name=${APP_NAME}-smoke-test
}

# Execute main function
main "$@"