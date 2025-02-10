import { Request } from 'express';

export interface OAuth2Config {
  serverUrl: string;
  clientId: string;
  clientSecret: string;
  redirectUri?: string;
  scope?: string[];
  sessionSupport?: boolean;
  jwksEndpoint?: string;
}

export interface TokenResponse {
  access_token: string;
  refresh_token?: string;
  token_type: string;
  expires_in: number;
  scope?: string;
}

export interface JWTPayload {
  sub: string;
  iss?: string;
  aud?: string;
  exp?: number;
  iat?: number;
  scope?: string[];
  [key: string]: any;
}

export interface SessionData {
  userId: string;
  accessToken: string;
  refreshToken?: string;
  expiresAt: Date;
  scope?: string[];
}

export interface ValidateOptions {
  scope?: string[];
  audience?: string;
  issuer?: string;
}

// Extend Express Request type to include user and session
declare global {
  namespace Express {
    interface Request {
      user?: JWTPayload;
      session?: SessionData;
    }
  }
}