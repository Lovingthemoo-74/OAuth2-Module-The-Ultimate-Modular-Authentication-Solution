# Express.js Integration Guide

This guide explains how to integrate the OAuth2 module with Express.js applications.

## Installation

```bash
npm install @company/oauth2-module express
```

## Basic Setup

```javascript
const express = require('express');
const { OAuth2Middleware, TokenValidator } = require('@company/oauth2-module');

const app = express();

// Configure OAuth2 middleware
const oauth2Config = {
  issuer: process.env.OAUTH2_ISSUER,
  audience: process.env.OAUTH2_AUDIENCE,
  jwksUri: process.env.OAUTH2_JWKS_URI,
};

const oauth2 = new OAuth2Middleware(oauth2Config);
const tokenValidator = new TokenValidator(oauth2Config);

// Add middleware to Express app
app.use(oauth2.initialize());
```

## Protected Routes

```javascript
// Protect specific routes
app.get('/api/protected', 
  oauth2.authenticate(), // Verify JWT token
  oauth2.authorize(['read']), // Check scopes
  (req, res) => {
    res.json({ message: 'Protected resource' });
  }
);

// Admin-only routes
app.post('/api/admin', 
  oauth2.authenticate(),
  oauth2.authorize(['admin']),
  (req, res) => {
    res.json({ message: 'Admin resource' });
  }
);
```

## OAuth2 Authorization Flow

```javascript
// Authorization endpoint
app.get('/oauth2/authorize', oauth2.handleAuthorize());

// Token endpoint
app.post('/oauth2/token', oauth2.handleToken());

// Callback endpoint
app.get('/oauth2/callback', 
  oauth2.handleCallback(),
  (req, res) => {
    res.redirect('/dashboard');
  }
);
```

## Client Implementation

```javascript
const { OAuth2Client } = require('@company/oauth2-module');

const client = new OAuth2Client({
  clientId: process.env.CLIENT_ID,
  clientSecret: process.env.CLIENT_SECRET,
  redirectUri: 'http://localhost:3000/oauth2/callback',
  scope: 'read write',
});

// Initiate login
app.get('/login', (req, res) => {
  const authUrl = client.getAuthorizationUrl({
    state: crypto.randomBytes(16).toString('hex'),
    codeChallenge: client.generateCodeChallenge(),
  });
  res.redirect(authUrl);
});
```

## Token Management

```javascript
// Token refresh middleware
app.use(oauth2.refreshTokens());

// Manual token refresh
app.post('/refresh', async (req, res) => {
  try {
    const refreshToken = req.body.refresh_token;
    const tokens = await client.refreshTokens(refreshToken);
    res.json(tokens);
  } catch (error) {
    res.status(401).json({ error: 'Invalid refresh token' });
  }
});
```

## Error Handling

```javascript
// OAuth2 error middleware
app.use(oauth2.errorHandler());

// Custom error handling
app.use((err, req, res, next) => {
  if (err.name === 'OAuth2Error') {
    res.status(err.status).json({
      error: err.code,
      error_description: err.message,
    });
    return;
  }
  next(err);
});
```

## Rate Limiting

```javascript
const { RateLimiter } = require('@company/oauth2-module');

const limiter = new RateLimiter({
  windowMs: 15 * 60 * 1000, // 15 minutes
  max: 100, // limit each IP to 100 requests per windowMs
});

app.use('/oauth2/', limiter);
```

## Audit Logging

```javascript
const { AuditLogger } = require('@company/oauth2-module');

const auditLogger = new AuditLogger({
  storage: 'redis',
  redisUrl: process.env.REDIS_URL,
});

app.use(oauth2.audit(auditLogger));
```

## CORS Configuration

```javascript
const cors = require('cors');

app.use(cors({
  origin: process.env.ALLOWED_ORIGINS.split(','),
  methods: ['GET', 'POST'],
  allowedHeaders: ['Authorization', 'Content-Type'],
  exposedHeaders: ['X-Token-Expired'],
  credentials: true,
}));
```

## Environment Variables

```bash
# .env file
OAUTH2_ISSUER=https://auth.example.com
OAUTH2_AUDIENCE=your-api
OAUTH2_JWKS_URI=https://auth.example.com/.well-known/jwks.json
CLIENT_ID=your-client-id
CLIENT_SECRET=your-client-secret
REDIS_URL=redis://localhost:6379
ALLOWED_ORIGINS=https://app.example.com,https://admin.example.com
```

## Security Best Practices

1. Always use HTTPS in production
2. Store tokens securely (preferably server-side)
3. Implement CSRF protection
4. Use secure session configuration
5. Enable rate limiting
6. Implement proper error handling
7. Use environment variables for sensitive data
8. Keep dependencies updated

## Testing

```javascript
const request = require('supertest');
const { mockOAuth2Server } = require('@company/oauth2-module/testing');

describe('OAuth2 Integration', () => {
  let mockServer;

  beforeAll(async () => {
    mockServer = await mockOAuth2Server.start();
  });

  afterAll(async () => {
    await mockServer.stop();
  });

  test('protected route requires authentication', async () => {
    const response = await request(app)
      .get('/api/protected')
      .expect(401);
    
    expect(response.body.error).toBe('unauthorized');
  });

  test('valid token grants access', async () => {
    const token = await mockServer.issueToken({
      sub: 'test-user',
      scope: 'read',
    });

    const response = await request(app)
      .get('/api/protected')
      .set('Authorization', `Bearer ${token}`)
      .expect(200);
    
    expect(response.body.message).toBe('Protected resource');
  });
});
```

## Troubleshooting

### Common Issues

1. Invalid token errors
   - Check token expiration
   - Verify audience and issuer
   - Ensure JWKS URI is accessible

2. CORS errors
   - Verify allowed origins configuration
   - Check request headers
   - Enable credentials if needed

3. Rate limiting issues
   - Check rate limit configuration
   - Monitor Redis connection
   - Review rate limit headers

### Debug Mode

```javascript
const debug = require('debug')('oauth2:debug');

oauth2.setDebug(true);
oauth2.on('debug', (message) => {
  debug(message);
});
```

## Support

For additional help:

- Check our [API documentation](../openapi.yaml)
- Visit our [community forum](https://forum.example.com)
- Submit issues on [GitHub](https://github.com/company/oauth2-module/issues)
- Contact support at support@example.com