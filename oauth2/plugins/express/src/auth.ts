import { Request, Response, NextFunction, RequestHandler } from 'express';
import axios from 'axios';
import jwt from 'jsonwebtoken';
import { OAuth2Config, TokenResponse, JWTPayload, ValidateOptions } from './types';

export class OAuth2Middleware {
  private config: OAuth2Config;
  private jwksCache: { [key: string]: any } = {};
  private lastJwksFetch: number = 0;
  private readonly jwksCacheDuration = 3600000; // 1 hour

  constructor(config: OAuth2Config) {
    this.config = config;
  }

  /**
   * Middleware to validate JWT tokens
   */
  validateToken(options: ValidateOptions = {}): RequestHandler {
    return async (req: Request, res: Response, next: NextFunction) => {
      try {
        const token = this.extractToken(req);
        if (!token) {
          return res.status(401).json({ error: 'No token provided' });
        }

        const payload = await this.verifyToken(token, options);
        req.user = payload;

        if (this.config.sessionSupport) {
          req.session = {
            userId: payload.sub,
            accessToken: token,
            expiresAt: new Date(payload.exp! * 1000),
            scope: payload.scope,
          };
        }

        next();
      } catch (error) {
        if (error instanceof jwt.JsonWebTokenError) {
          return res.status(401).json({ error: 'Invalid token' });
        }
        next(error);
      }
    };
  }

  /**
   * Middleware to check required scopes
   */
  requireScope(scope: string | string[]): RequestHandler {
    const requiredScopes = Array.isArray(scope) ? scope : [scope];
    
    return (req: Request, res: Response, next: NextFunction) => {
      const userScopes = req.user?.scope || [];
      
      const hasRequiredScopes = requiredScopes.every(scope =>
        userScopes.includes(scope)
      );

      if (!hasRequiredScopes) {
        return res.status(403).json({ error: 'Insufficient scope' });
      }

      next();
    };
  }

  /**
   * Exchange authorization code for tokens
   */
  async exchangeCode(code: string): Promise<TokenResponse> {
    const params = new URLSearchParams({
      grant_type: 'authorization_code',
      code,
      client_id: this.config.clientId,
      client_secret: this.config.clientSecret,
      redirect_uri: this.config.redirectUri || '',
    });

    const response = await axios.post(
      `${this.config.serverUrl}/oauth/token`,
      params.toString(),
      {
        headers: {
          'Content-Type': 'application/x-www-form-urlencoded',
        },
      }
    );

    return response.data;
  }

  /**
   * Refresh access token
   */
  async refreshToken(refreshToken: string): Promise<TokenResponse> {
    const params = new URLSearchParams({
      grant_type: 'refresh_token',
      refresh_token: refreshToken,
      client_id: this.config.clientId,
      client_secret: this.config.clientSecret,
    });

    const response = await axios.post(
      `${this.config.serverUrl}/oauth/token`,
      params.toString(),
      {
        headers: {
          'Content-Type': 'application/x-www-form-urlencoded',
        },
      }
    );

    return response.data;
  }

  /**
   * Verify JWT token
   */
  private async verifyToken(token: string, options: ValidateOptions = {}): Promise<JWTPayload> {
    const decodedToken = jwt.decode(token, { complete: true });
    if (!decodedToken || typeof decodedToken === 'string') {
      throw new jwt.JsonWebTokenError('Invalid token');
    }

    const kid = decodedToken.header.kid;
    if (!kid) {
      throw new jwt.JsonWebTokenError('Token missing key ID');
    }
    const key = await this.getPublicKey(kid);

    const verifyOptions: jwt.VerifyOptions = {
      algorithms: ['RS256'],
      ...options,
    };

    const payload = jwt.verify(token, key, verifyOptions) as JWTPayload;

    // Validate scope if required
    if (options.scope) {
      const requiredScopes = Array.isArray(options.scope) ? options.scope : [options.scope];
      const hasRequiredScopes = requiredScopes.every(scope =>
        payload.scope?.includes(scope)
      );

      if (!hasRequiredScopes) {
        throw new Error('Insufficient scope');
      }
    }

    return payload;
  }

  /**
   * Get public key from JWKS endpoint
   */
  private async getPublicKey(kid: string): Promise<string> {
    if (!this.config.jwksEndpoint) {
      throw new Error('JWKS endpoint not configured');
    }

    // Check cache first
    if (
      this.jwksCache[kid] &&
      Date.now() - this.lastJwksFetch < this.jwksCacheDuration
    ) {
      return this.jwksCache[kid];
    }

    // Fetch new keys
    const response = await axios.get(this.config.jwksEndpoint);
    const keys = response.data.keys;

    // Update cache
    this.jwksCache = {};
    this.lastJwksFetch = Date.now();

    for (const key of keys) {
      this.jwksCache[key.kid] = this.convertJwkToPem(key);
    }

    if (!this.jwksCache[kid]) {
      throw new Error('Public key not found');
    }

    return this.jwksCache[kid];
  }

  /**
   * Convert JWK to PEM format
   */
  private convertJwkToPem(jwk: any): string {
    // This is a placeholder - in a real implementation,
    // you would use a library like 'jwk-to-pem' to convert
    // the JWK to PEM format
    return jwk;
  }

  /**
   * Extract token from request
   */
  private extractToken(req: Request): string | null {
    if (req.headers.authorization?.startsWith('Bearer ')) {
      return req.headers.authorization.substring(7);
    }

    if (req.query.access_token) {
      return req.query.access_token as string;
    }

    return null;
  }
}