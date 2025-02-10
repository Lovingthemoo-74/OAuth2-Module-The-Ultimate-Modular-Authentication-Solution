# @company/oauth2-express

Express.js middleware and utilities for OAuth2 authentication, integrating with our OAuth2 server.

## Features

- OAuth2 token validation and verification
- JWT handling with JWKS support
- Session management integration
- Scope-based authorization
- Token refresh handling
- Concurrent session control
- TypeScript support

## Installation

```bash
npm install @company/oauth2-express
```

## Quick Start

```typescript
import express from 'express';
import { createMiddleware } from '@company/oauth2-express';

const app = express();

const { oauth2, session } = createMiddleware({
  serverUrl: 'https://oauth2.example.com',
  clientId: 'your-client-id',
  clientSecret: 'your-client-secret',
  sessionSupport: true,
  jwksEndpoint: 'https://oauth2.example.com/.well-known/jwks.json',
});

// Protect routes with OAuth2 authentication
app.use('/api', oauth2.validateToken());

// Add scope-based protection
app.use('/api/admin', oauth2.requireScope('admin'));

// Enable session support
app.use('/api', session.validateSession());
```

## Configuration

The middleware accepts the following configuration options:

```typescript
interface OAuth2Config {
  serverUrl: string;          // OAuth2 server URL
  clientId: string;           // OAuth2 client ID
  clientSecret: string;       // OAuth2 client secret
  redirectUri?: string;       // OAuth2 redirect URI
  scope?: string[];          // Default scopes
  sessionSupport?: boolean;   // Enable session support
  jwksEndpoint?: string;     // JWKS endpoint for key rotation
}
```

## OAuth2 Middleware

### Token Validation

```typescript
// Validate tokens on protected routes
app.use('/api', oauth2.validateToken());

// With specific validation options
app.use('/api', oauth2.validateToken({
  scope: ['read', 'write'],
  audience: 'api.example.com',
  issuer: 'oauth2.example.com'
}));
```

### Scope Protection

```typescript
// Require specific scopes
app.use('/api/admin', oauth2.requireScope('admin'));
app.use('/api/users', oauth2.requireScope(['read:users', 'write:users']));
```

### Token Exchange

```typescript
// Handle authorization code exchange
app.post('/auth/callback', async (req, res) => {
  try {
    const { code } = req.query;
    const tokens = await oauth2.exchangeCode(code as string);
    res.json(tokens);
  } catch (error) {
    res.status(401).json({ error: 'Authentication failed' });
  }
});

// Handle token refresh
app.post('/auth/refresh', async (req, res) => {
  try {
    const { refresh_token } = req.body;
    const tokens = await oauth2.refreshToken(refresh_token);
    res.json(tokens);
  } catch (error) {
    res.status(401).json({ error: 'Token refresh failed' });
  }
});
```

## Session Management

### Session Validation

```typescript
// Enable session support
app.use('/api', session.validateSession());

// Require specific session scopes
app.use('/api/premium', session.requireSessionScope('premium'));
```

### Session Operations

```typescript
// Create a new session
const session = await sessionMiddleware.createSession(
  userId,
  accessToken,
  refreshToken,
  ['read', 'write']
);

// Get user sessions
const sessions = await sessionMiddleware.getUserSessions(userId, accessToken);

// Invalidate a session
await sessionMiddleware.invalidateSession(sessionId, accessToken);

// Invalidate all user sessions
await sessionMiddleware.invalidateUserSessions(userId, accessToken);
```

## Type Definitions

The package includes TypeScript definitions for all middleware components and extends the Express Request type:

```typescript
declare global {
  namespace Express {
    interface Request {
      user?: JWTPayload;
      session?: SessionData;
    }
  }
}
```

## Error Handling

The middleware throws standard HTTP errors that can be caught using Express error handling:

```typescript
app.use((err: any, req: Request, res: Response, next: NextFunction) => {
  if (err.name === 'JsonWebTokenError') {
    return res.status(401).json({ error: 'Invalid token' });
  }
  if (err.name === 'TokenExpiredError') {
    return res.status(401).json({ error: 'Token expired' });
  }
  next(err);
});
```

## Security Considerations

- Always use HTTPS in production
- Keep client secrets secure
- Regularly rotate JWKS keys
- Monitor session activity
- Implement rate limiting
- Use secure session storage
- Enable brute force protection

## Contributing

Please read our [Contributing Guide](../../CONTRIBUTING.md) for details on our code of conduct and the process for submitting pull requests.

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.