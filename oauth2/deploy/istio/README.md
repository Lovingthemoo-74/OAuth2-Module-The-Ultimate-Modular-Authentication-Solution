# Service Mesh Integration with Istio

This directory contains Istio service mesh configurations for the OAuth2 service and its dependencies.

## Features

- Secure gateway configuration with HTTPS
- mTLS encryption for service-to-service communication
- Traffic management with circuit breaking and retries
- Authorization policies for fine-grained access control
- Telemetry configuration for monitoring and tracing
- External service integration for identity providers

## Prerequisites

- Kubernetes cluster with Istio installed
- Istio version >= 1.12
- `istioctl` CLI tool
- TLS certificate for the OAuth2 service domain

## Configuration Files

### 1. oauth2-gateway.yaml
- Gateway configuration for external access
- Virtual service for routing
- Authorization policies
- mTLS configuration
- Traffic management policies

### 2. dependencies.yaml
- Redis service mesh configuration
- External identity provider integration
- Circuit breaker settings
- Retry policies
- Telemetry configuration

## Deployment

1. Create TLS secret for the gateway:
```bash
kubectl create secret tls oauth2-tls-cert \
  --key=/path/to/tls.key \
  --cert=/path/to/tls.crt \
  -n istio-system
```

2. Apply the Istio configurations:
```bash
kubectl apply -f oauth2-gateway.yaml
kubectl apply -f dependencies.yaml
```

3. Verify the deployment:
```bash
# Check gateway status
kubectl get gateway oauth2-gateway

# Check virtual services
kubectl get virtualservice

# Check destination rules
kubectl get destinationrule

# Check authorization policies
kubectl get authorizationpolicy
```

## Security Features

### Authentication
- External traffic secured with TLS
- Service-to-service communication secured with mTLS
- JWT validation at the gateway level

### Authorization
- Fine-grained access control with AuthorizationPolicy
- Service account-based authorization
- Method and path-based rules

### Network Security
- Strict mTLS mode for all service communication
- Secure external service access
- Rate limiting and circuit breaking

## Traffic Management

### Circuit Breaking
```yaml
connectionPool:
  tcp:
    maxConnections: 100
  http:
    http1MaxPendingRequests: 1
    maxRequestsPerConnection: 10
outlierDetection:
  consecutive5xxErrors: 5
  interval: 30s
  baseEjectionTime: 30s
```

### Retry Policy
```yaml
retries:
  attempts: 3
  perTryTimeout: 2s
  retryOn: connect-failure,refused-stream,unavailable
```

## Monitoring & Telemetry

### Tracing
- Jaeger integration for distributed tracing
- 100% sampling rate for development (adjust for production)

### Metrics
- Prometheus metrics collection
- Custom metric overrides for detailed monitoring

### Logging
- Access logging with Envoy
- Detailed request/response logging

## External Service Integration

### Identity Providers
- Secure external service entries
- TLS configuration for external APIs
- Retry and timeout policies
- Load balancing configuration

## Production Considerations

1. TLS Certificate Management
   - Use cert-manager for automated certificate management
   - Configure automatic rotation
   - Monitor certificate expiration

2. Resource Limits
   - Adjust connection pool settings based on load testing
   - Configure appropriate timeouts
   - Set realistic retry limits

3. Security
   - Review and adjust authorization policies
   - Monitor mTLS certificate rotation
   - Regular security audit of mesh configuration

4. Monitoring
   - Set up alerts for circuit breaker events
   - Monitor retry rates and latency
   - Track error rates and types

## Troubleshooting

### Common Issues

1. Gateway Connection Issues
```bash
# Check gateway pods
kubectl get pods -n istio-system

# Check gateway events
kubectl describe gateway oauth2-gateway
```

2. mTLS Problems
```bash
# Verify mTLS policy
kubectl get peerauthentication

# Check proxy certificates
istioctl proxy-config secret <pod-name>
```

3. Authorization Failures
```bash
# Check authorization policies
kubectl get authorizationpolicy

# View policy details
kubectl describe authorizationpolicy oauth2-authz
```

### Debug Commands

```bash
# Check proxy configuration
istioctl proxy-config all <pod-name>

# View service configuration
istioctl analyze

# Check mesh status
istioctl proxy-status
```

## Maintenance

### Regular Tasks
1. Review and update security policies
2. Monitor and adjust circuit breaker thresholds
3. Update external service configurations
4. Rotate security certificates
5. Audit authorization policies

### Updates
1. Test configuration changes in staging
2. Use canary deployments for updates
3. Monitor metrics during updates
4. Maintain backup of configurations

## References

- [Istio Documentation](https://istio.io/docs/)
- [Istio Security](https://istio.io/docs/concepts/security/)
- [Traffic Management](https://istio.io/docs/concepts/traffic-management/)
- [Istio Best Practices](https://istio.io/docs/ops/best-practices/)