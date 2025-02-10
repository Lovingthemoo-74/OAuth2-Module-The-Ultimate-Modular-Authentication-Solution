import { OAuth2Middleware } from './auth';
import { SessionMiddleware } from './session';
import { OAuth2Config } from './types';

export * from './types';

/**
 * Create OAuth2 middleware instance
 */
export function createOAuth2Middleware(config: OAuth2Config): OAuth2Middleware {
  return new OAuth2Middleware(config);
}

/**
 * Create session middleware instance
 */
export function createSessionMiddleware(config: OAuth2Config): SessionMiddleware {
  return new SessionMiddleware(config);
}

/**
 * Helper function to create both OAuth2 and session middleware
 */
export function createMiddleware(config: OAuth2Config): {
  oauth2: OAuth2Middleware;
  session: SessionMiddleware;
} {
  return {
    oauth2: createOAuth2Middleware(config),
    session: createSessionMiddleware(config),
  };
}

// Example usage:
/*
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

// Add session scope protection
app.use('/api/premium', session.requireSessionScope('premium'));

// Handle token exchange
app.post('/auth/callback', async (req, res) => {
  try {
    const { code } = req.query;
    const tokens = await oauth2.exchangeCode(code as string);
    
    // Create session if session support is enabled
    if (config.sessionSupport) {
      const session = await session.createSession(
        tokens.user_id,
        tokens.access_token,
        tokens.refresh_token,
        tokens.scope?.split(' ')
      );
      res.setHeader('X-Session-ID', session.id);
    }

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

// Get user sessions
app.get('/sessions', oauth2.validateToken(), async (req, res) => {
  try {
    const sessions = await session.getUserSessions(
      req.user!.sub,
      req.headers.authorization!.split(' ')[1]
    );
    res.json(sessions);
  } catch (error) {
    res.status(500).json({ error: 'Failed to fetch sessions' });
  }
});

// Invalidate session
app.delete('/sessions/:sessionId', oauth2.validateToken(), async (req, res) => {
  try {
    await session.invalidateSession(
      req.params.sessionId,
      req.headers.authorization!.split(' ')[1]
    );
    res.status(204).end();
  } catch (error) {
    res.status(500).json({ error: 'Failed to invalidate session' });
  }
});
*/