# OAuth2 Module API Guide

## Overview

This guide provides detailed information about using the OAuth2 Module API, including authentication flows, best practices, and examples.

## Table of Contents
1. [Authentication Flows](#authentication-flows)
2. [API Endpoints](#api-endpoints)
3. [Security Best Practices](#security-best-practices)
4. [Examples](#examples)
5. [Error Handling](#error-handling)
6. [Rate Limiting](#rate-limiting)
7. [Versioning](#versioning)

## Authentication Flows

### Authorization Code Flow
```mermaid
sequenceDiagram
    participant User
    participant Client
    participant Auth Server
    participant Resource Server

    User->>Client: Initiate Login
    Client->>Auth Server: Authorization Request
    Auth Server->>User: Login & Consent
    User->>Auth Server: Approve
    Auth Server->>Client: Authorization Code
    Client->>Auth Server: Token Request + Code
    Auth Server->>Client: Access Token
    Client->>Resource Server: API Request + Token
```

### Device Code Flow
```mermaid
sequenceDiagram
    participant Device
    participant Auth Server
    participant User
    participant Browser

    Device->>Auth Server: Device Code Request
    Auth Server->>Device: Device + User Code
    Device->>User: Show User Code
    User->>Browser: Visit URL
    Browser->>Auth Server: Enter User Code
    User->>Auth Server: Approve
    Device->>Auth Server: Poll for Token
    Auth Server->>Device: Access Token
```

## API Endpoints

### Token Generation
```http
POST /v2/oauth/token
Content-Type: application/x-www-form-urlencoded

grant_type=authorization_code&
code=AUTH_CODE&
client_id=CLIENT_ID&
client_secret=CLIENT_SECRET&
redirect_uri=REDIRECT_URI
```

Response:
```json
{
    "access_token": "eyJ0eXAi...",
    "token_type": "Bearer",
    "expires_in": 3600,
    "refresh_token": "eyJ0eXAi...",
    "scope": "read write"
}
```

### Token Introspection
```http
POST /v2/oauth/token/introspect
Authorization: Bearer ACCESS_TOKEN
Content-Type: application/x-www-form-urlencoded

token=TOKEN_TO_INTROSPECT
```

Response:
```json
{
    "active": true,
    "scope": "read write",
    "client_id": "example-client",
    "username": "john.doe",
    "exp": 1612345678,
    "iat": 1612342078
}
```

## Security Best Practices

### Token Security
1. **Always use HTTPS**
   - All API endpoints require HTTPS
   - Invalid certificates are rejected
   - Certificate pinning is recommended

2. **Token Storage**
   - Never store tokens in localStorage
   - Use secure HTTP-only cookies
   - Implement proper token rotation

3. **PKCE Implementation**
```javascript
// Generate code verifier
const verifier = generateRandomString(128);

// Generate code challenge
const challenge = base64URLEncode(
    await crypto.subtle.digest('SHA-256', verifier)
);

// Include in authorization request
const authUrl = `${authEndpoint}?response_type=code&client_id=${clientId}&code_challenge=${challenge}&code_challenge_method=S256`;
```

## Examples

### Node.js Client
```javascript
const oauth2 = require('@company/oauth2-client');

const client = new oauth2.Client({
    clientId: 'YOUR_CLIENT_ID',
    clientSecret: 'YOUR_CLIENT_SECRET',
    redirectUri: 'https://your-app.com/callback'
});

// Authorization Code Flow
async function getToken(authCode) {
    try {
        const token = await client.getTokenFromCode(authCode);
        return token;
    } catch (error) {
        console.error('Token error:', error);
        throw error;
    }
}

// Device Flow
async function startDeviceFlow() {
    try {
        const deviceCode = await client.getDeviceCode();
        console.log('User code:', deviceCode.userCode);
        console.log('Verification URL:', deviceCode.verificationUri);
        
        const token = await client.pollForToken(deviceCode);
        return token;
    } catch (error) {
        console.error('Device flow error:', error);
        throw error;
    }
}
```

### Python Client
```python
from company_oauth2 import OAuth2Client

client = OAuth2Client(
    client_id='YOUR_CLIENT_ID',
    client_secret='YOUR_CLIENT_SECRET',
    redirect_uri='https://your-app.com/callback'
)

# Authorization Code Flow
async def get_token(auth_code):
    try:
        token = await client.get_token_from_code(auth_code)
        return token
    except OAuth2Error as e:
        print(f'Token error: {e}')
        raise

# Device Flow
async def start_device_flow():
    try:
        device_code = await client.get_device_code()
        print(f'User code: {device_code.user_code}')
        print(f'Verification URL: {device_code.verification_uri}')
        
        token = await client.poll_for_token(device_code)
        return token
    except OAuth2Error as e:
        print(f'Device flow error: {e}')
        raise
```

## Error Handling

### Common Error Codes
| Code | Description | Resolution |
|------|-------------|------------|
| 400  | Bad Request | Check request parameters |
| 401  | Unauthorized | Token expired or invalid |
| 403  | Forbidden | Insufficient permissions |
| 429  | Too Many Requests | Implement rate limiting |

### Error Response Format
```json
{
    "error": "invalid_request",
    "error_description": "Missing required parameter: grant_type",
    "error_uri": "https://docs.company.com/oauth2/errors#invalid_request"
}
```

### Error Types
1. **Authentication Errors**
   - invalid_client
   - invalid_grant
   - invalid_token

2. **Authorization Errors**
   - insufficient_scope
   - unauthorized_client
   - access_denied

3. **Protocol Errors**
   - invalid_request
   - unsupported_grant_type
   - server_error

## Rate Limiting

### Headers
```http
X-RateLimit-Limit: 100
X-RateLimit-Remaining: 95
X-RateLimit-Reset: 1612345678
```

### Best Practices
1. Implement exponential backoff
2. Use bulk operations when possible
3. Cache responses appropriately
4. Monitor rate limit headers

### Example Retry Logic
```javascript
async function fetchWithRetry(url, options, maxRetries = 3) {
    for (let i = 0; i < maxRetries; i++) {
        try {
            const response = await fetch(url, options);
            
            if (response.status === 429) {
                const resetTime = response.headers.get('X-RateLimit-Reset');
                await sleep(calculateBackoff(i, resetTime));
                continue;
            }
            
            return response;
        } catch (error) {
            if (i === maxRetries - 1) throw error;
            await sleep(calculateBackoff(i));
        }
    }
}
```

## Versioning

### API Versions
- v2 (Current): /v2/oauth/*
- v1 (Legacy): /v1/oauth/* (Deprecated)

### Version Headers
```http
Accept: application/vnd.company.oauth2.v2+json
```

### Migration Guide
1. Update client libraries
2. Test in staging environment
3. Update API endpoints
4. Verify token handling
5. Update error handling

## Support

- [API Status](https://status.company.com)
- [Documentation](https://docs.company.com/oauth2)
- [GitHub Issues](https://github.com/company/oauth2-module/issues)
- [Support Portal](https://support.company.com)

## Contributing

1. Read our [Contributing Guide](CONTRIBUTING.md)
2. Submit issues and PRs
3. Follow our [Code of Conduct](CODE_OF_CONDUCT.md)
4. Join our [Discord Community](https://discord.gg/oauth2-module)