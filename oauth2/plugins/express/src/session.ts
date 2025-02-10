import { Request, Response, NextFunction, RequestHandler } from 'express';
import axios from 'axios';
import { OAuth2Config, SessionData } from './types';

export class SessionMiddleware {
  private config: OAuth2Config;
  private readonly sessionHeader = 'X-Session-ID';

  constructor(config: OAuth2Config) {
    if (!config.sessionSupport) {
      throw new Error('Session support must be enabled in config');
    }
    this.config = config;
  }

  /**
   * Middleware to validate and sync session with OAuth2 server
   */
  validateSession(): RequestHandler {
    return async (req: Request, res: Response, next: NextFunction) => {
      try {
        const sessionId = this.extractSessionId(req);
        if (!sessionId) {
          return res.status(401).json({ error: 'No session ID provided' });
        }

        // Validate session with OAuth2 server
        const session = await this.validateSessionWithServer(sessionId);
        req.session = session;

        // Add session ID to response header for client tracking
        res.setHeader(this.sessionHeader, sessionId);

        next();
      } catch (error) {
        if (axios.isAxiosError(error)) {
          if (error.response?.status === 401) {
            return res.status(401).json({ error: 'Invalid or expired session' });
          }
        }
        next(error);
      }
    };
  }

  /**
   * Middleware to require specific session scopes
   */
  requireSessionScope(scope: string | string[]): RequestHandler {
    const requiredScopes = Array.isArray(scope) ? scope : [scope];
    
    return (req: Request, res: Response, next: NextFunction) => {
      if (!req.session) {
        return res.status(401).json({ error: 'No active session' });
      }

      const sessionScopes = req.session.scope || [];
      const hasRequiredScopes = requiredScopes.every(scope =>
        sessionScopes.includes(scope)
      );

      if (!hasRequiredScopes) {
        return res.status(403).json({ error: 'Insufficient session scope' });
      }

      next();
    };
  }

  /**
   * Create a new session
   */
  async createSession(userId: string, accessToken: string, refreshToken?: string, scope?: string[]): Promise<SessionData> {
    const response = await axios.post(
      `${this.config.serverUrl}/session`,
      {
        user_id: userId,
        access_token: accessToken,
        refresh_token: refreshToken,
        scope,
        metadata: {
          user_agent: typeof window !== 'undefined' ? window.navigator.userAgent : 'server-side',
          device_info: this.getDeviceInfo(),
        },
      },
      {
        headers: {
          Authorization: `Bearer ${accessToken}`,
        },
      }
    );

    return response.data;
  }

  /**
   * Invalidate a session
   */
  async invalidateSession(sessionId: string, accessToken: string): Promise<void> {
    await axios.delete(
      `${this.config.serverUrl}/session/${sessionId}`,
      {
        headers: {
          Authorization: `Bearer ${accessToken}`,
        },
      }
    );
  }

  /**
   * Invalidate all sessions for a user
   */
  async invalidateUserSessions(userId: string, accessToken: string): Promise<void> {
    await axios.delete(
      `${this.config.serverUrl}/sessions/user/${userId}`,
      {
        headers: {
          Authorization: `Bearer ${accessToken}`,
        },
      }
    );
  }

  /**
   * Get all active sessions for a user
   */
  async getUserSessions(userId: string, accessToken: string): Promise<SessionData[]> {
    const response = await axios.get(
      `${this.config.serverUrl}/sessions/user/${userId}`,
      {
        headers: {
          Authorization: `Bearer ${accessToken}`,
        },
      }
    );

    return response.data;
  }

  private async validateSessionWithServer(sessionId: string): Promise<SessionData> {
    const response = await axios.get(
      `${this.config.serverUrl}/session/${sessionId}`,
      {
        headers: {
          [this.sessionHeader]: sessionId,
        },
      }
    );

    return response.data;
  }

  private extractSessionId(req: Request): string | null {
    return req.header(this.sessionHeader) || null;
  }

  private getDeviceInfo(): string {
    if (typeof window === 'undefined') {
      return 'server-side';
    }

    const { userAgent } = window.navigator;
    const deviceInfo: string[] = [];

    // Extract browser info
    const browserMatch = userAgent.match(/(chrome|safari|firefox|msie|trident(?=\/))\/?\s*(\d+)/i) || [];
    if (browserMatch[1]) {
      deviceInfo.push(`${browserMatch[1]} ${browserMatch[2]}`);
    }

    // Extract OS info
    const osMatch = userAgent.match(/\((.*?)\)/);
    if (osMatch) {
      deviceInfo.push(osMatch[1]);
    }

    return deviceInfo.join(', ');
  }
}