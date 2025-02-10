# Authorization Code Flow with PKCE

This example demonstrates implementing the OAuth2 Authorization Code flow with PKCE (Proof Key for Code Exchange) for enhanced security.

## Overview

PKCE prevents authorization code interception attacks by adding a cryptographic challenge to the authorization code flow.

## Implementation

### 1. Generate Code Verifier and Challenge

```javascript
const crypto = require('crypto');

function base64URLEncode(buffer) {
  return buffer
    .toString('base64')
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
    .replace(/=/g, '');
}

function generateCodeVerifier() {
  return base64URLEncode(crypto.randomBytes(32));
}

function generateCodeChallenge(verifier) {
  const hash = crypto.createHash('sha256')
    .update(verifier)
    .digest();
  return base64URLEncode(hash);
}

// Usage
const codeVerifier = generateCodeVerifier();
const codeChallenge = generateCodeChallenge(codeVerifier);
```

### 2. Authorization Request

```javascript
const { OAuth2Client } = require('@company/oauth2-module');

const client = new OAuth2Client({
  clientId: 'your-client-id',
  redirectUri: 'https://your-app.com/callback',
  authorizationEndpoint: 'https://auth-server.com/authorize',
  tokenEndpoint: 'https://auth-server.com/token',
  scope: 'read write',
});

// Store code verifier for later use
session.codeVerifier = codeVerifier;

const authorizationUrl = client.getAuthorizationUrl({
  codeChallenge,
  codeChallengeMethod: 'S256',
  state: crypto.randomBytes(16).toString('hex'),
});

res.redirect(authorizationUrl);
```

### 3. Authorization Callback

```javascript
app.get('/callback', async (req, res) => {
  try {
    const { code, state } = req.query;
    
    // Verify state to prevent CSRF
    if (state !== session.state) {
      throw new Error('Invalid state parameter');
    }

    // Exchange code for tokens using stored verifier
    const tokens = await client.getToken({
      code,
      codeVerifier: session.codeVerifier,
    });

    // Store tokens securely
    await tokenStorage.save(tokens);

    // Clean up session
    delete session.codeVerifier;
    delete session.state;

    res.redirect('/dashboard');
  } catch (error) {
    res.status(400).json({
      error: 'authorization_failed',
      error_description: error.message,
    });
  }
});
```

### 4. Token Refresh

```javascript
async function refreshTokens() {
  try {
    const tokens = await tokenStorage.get();
    
    if (!tokens.refresh_token) {
      throw new Error('No refresh token available');
    }

    const newTokens = await client.refreshToken(tokens.refresh_token);
    
    // Update stored tokens
    await tokenStorage.save(newTokens);
    
    return newTokens;
  } catch (error) {
    // Handle refresh failure
    throw new Error('Token refresh failed: ' + error.message);
  }
}
```

### 5. Protected API Calls

```javascript
async function callApi(endpoint) {
  try {
    let tokens = await tokenStorage.get();

    // Check if access token is expired
    if (isTokenExpired(tokens.access_token)) {
      tokens = await refreshTokens();
    }

    const response = await fetch(endpoint, {
      headers: {
        Authorization: `Bearer ${tokens.access_token}`,
      },
    });

    if (!response.ok) {
      throw new Error(`API call failed: ${response.statusText}`);
    }

    return response.json();
  } catch (error) {
    // Handle API call failure
    throw new Error('API call failed: ' + error.message);
  }
}
```

## Security Considerations

1. **Code Verifier Storage**
   - Store code verifier securely in session
   - Clear after token exchange
   - Use secure session configuration

2. **State Parameter**
   - Always include state parameter
   - Use cryptographically secure random values
   - Verify on callback

3. **Token Storage**
   - Store tokens securely (preferably server-side)
   - Encrypt if storing client-side
   - Implement proper token rotation

4. **Error Handling**
   - Handle all error cases gracefully
   - Provide clear error messages
   - Log security-relevant events

## Complete Example

```javascript
const express = require('express');
const session = require('express-session');
const { OAuth2Client } = require('@company/oauth2-module');

const app = express();

// Configure session middleware
app.use(session({
  secret: process.env.SESSION_SECRET,
  resave: false,
  saveUninitialized: false,
  cookie: {
    secure: true,
    httpOnly: true,
    maxAge: 24 * 60 * 60 * 1000, // 24 hours
  },
}));

// Initialize OAuth2 client
const client = new OAuth2Client({
  clientId: process.env.CLIENT_ID,
  redirectUri: process.env.REDIRECT_URI,
  authorizationEndpoint: process.env.AUTH_ENDPOINT,
  tokenEndpoint: process.env.TOKEN_ENDPOINT,
  scope: 'read write',
});

// Start authorization flow
app.get('/login', (req, res) => {
  const codeVerifier = generateCodeVerifier();
  const codeChallenge = generateCodeChallenge(codeVerifier);
  const state = crypto.randomBytes(16).toString('hex');

  // Store in session
  req.session.codeVerifier = codeVerifier;
  req.session.state = state;

  const authUrl = client.getAuthorizationUrl({
    codeChallenge,
    codeChallengeMethod: 'S256',
    state,
  });

  res.redirect(authUrl);
});

// Handle callback
app.get('/callback', async (req, res) => {
  try {
    const { code, state } = req.query;
    
    if (state !== req.session.state) {
      throw new Error('Invalid state parameter');
    }

    const tokens = await client.getToken({
      code,
      codeVerifier: req.session.codeVerifier,
    });

    // Store tokens in session
    req.session.tokens = tokens;

    // Clean up
    delete req.session.codeVerifier;
    delete req.session.state;

    res.redirect('/dashboard');
  } catch (error) {
    res.status(400).json({
      error: 'authorization_failed',
      error_description: error.message,
    });
  }
});

// Protected route
app.get('/api/protected', async (req, res) => {
  try {
    const tokens = req.session.tokens;

    if (!tokens) {
      throw new Error('Not authenticated');
    }

    if (isTokenExpired(tokens.access_token)) {
      const newTokens = await client.refreshToken(tokens.refresh_token);
      req.session.tokens = newTokens;
    }

    // Make API call
    const data = await callApi('https://api.example.com/data');
    res.json(data);
  } catch (error) {
    res.status(401).json({
      error: 'unauthorized',
      error_description: error.message,
    });
  }
});

app.listen(3000, () => {
  console.log('Server running on port 3000');
});
```

## Testing

```javascript
const request = require('supertest');
const { mockOAuth2Server } = require('@company/oauth2-module/testing');

describe('PKCE Flow', () => {
  let mockServer;

  beforeAll(async () => {
    mockServer = await mockOAuth2Server.start();
  });

  afterAll(async () => {
    await mockServer.stop();
  });

  test('authorization request includes PKCE parameters', async () => {
    const response = await request(app)
      .get('/login')
      .expect(302);

    const location = response.headers.location;
    expect(location).toContain('code_challenge=');
    expect(location).toContain('code_challenge_method=S256');
  });

  test('callback validates PKCE challenge', async () => {
    const code = await mockServer.issueCode({
      client_id: 'test-client',
      code_challenge: 'invalid-challenge',
    });

    const response = await request(app)
      .get(`/callback?code=${code}`)
      .expect(400);

    expect(response.body.error).toBe('authorization_failed');
  });
});
```

## Additional Resources

- [OAuth2 PKCE RFC](https://tools.ietf.org/html/rfc7636)
- [Security Best Practices](../security/best-practices.md)
- [Token Management Guide](../token-management/README.md)
- [Error Handling Guide](error-handling.md)