import React, { useState, useEffect } from 'react';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  Paper,
  Button,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  TextField,
  IconButton,
  Typography,
  Box,
  Chip,
  Tooltip,
} from '@mui/material';
import {
  Delete as DeleteIcon,
  Refresh as RefreshIcon,
  Search as SearchIcon,
  Info as InfoIcon,
} from '@mui/icons-material';
import { format } from 'date-fns';

interface Token {
  id: string;
  userId: string;
  type: 'access' | 'refresh';
  expiresAt: string;
  scopes: string[];
  isRevoked: boolean;
  createdAt: string;
  lastUsed: string;
}

interface TokenDetailsProps {
  token: Token;
  onClose: () => void;
}

const TokenDetails: React.FC<TokenDetailsProps> = ({ token, onClose }) => (
  <Dialog open={true} onClose={onClose} maxWidth="md" fullWidth>
    <DialogTitle>Token Details</DialogTitle>
    <DialogContent>
      <Box sx={{ p: 2 }}>
        <Typography variant="subtitle1">ID: {token.id}</Typography>
        <Typography variant="subtitle1">User ID: {token.userId}</Typography>
        <Typography variant="subtitle1">Type: {token.type}</Typography>
        <Typography variant="subtitle1">
          Expires: {format(new Date(token.expiresAt), 'PPpp')}
        </Typography>
        <Typography variant="subtitle1">
          Created: {format(new Date(token.createdAt), 'PPpp')}
        </Typography>
        <Typography variant="subtitle1">
          Last Used: {format(new Date(token.lastUsed), 'PPpp')}
        </Typography>
        <Typography variant="subtitle1">Status: {token.isRevoked ? 'Revoked' : 'Active'}</Typography>
        <Typography variant="subtitle1">Scopes:</Typography>
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1, mt: 1 }}>
          {token.scopes.map((scope) => (
            <Chip key={scope} label={scope} color="primary" variant="outlined" />
          ))}
        </Box>
      </Box>
    </DialogContent>
    <DialogActions>
      <Button onClick={onClose}>Close</Button>
    </DialogActions>
  </Dialog>
);

const TokenManagement: React.FC = () => {
  const [tokens, setTokens] = useState<Token[]>([]);
  const [loading, setLoading] = useState(true);
  const [searchTerm, setSearchTerm] = useState('');
  const [selectedToken, setSelectedToken] = useState<Token | null>(null);
  const [confirmRevoke, setConfirmRevoke] = useState<string | null>(null);

  useEffect(() => {
    fetchTokens();
  }, []);

  const fetchTokens = async () => {
    try {
      setLoading(true);
      const response = await fetch('/api/admin/tokens');
      const data = await response.json();
      setTokens(data);
    } catch (error) {
      console.error('Failed to fetch tokens:', error);
    } finally {
      setLoading(false);
    }
  };

  const handleRevoke = async (tokenId: string) => {
    try {
      await fetch(`/api/admin/tokens/${tokenId}/revoke`, {
        method: 'POST',
      });
      fetchTokens();
    } catch (error) {
      console.error('Failed to revoke token:', error);
    }
    setConfirmRevoke(null);
  };

  const handleRefresh = async (userId: string) => {
    try {
      await fetch(`/api/admin/tokens/${userId}/refresh`, {
        method: 'POST',
      });
      fetchTokens();
    } catch (error) {
      console.error('Failed to refresh tokens:', error);
    }
  };

  const filteredTokens = tokens.filter(
    (token) =>
      token.id.toLowerCase().includes(searchTerm.toLowerCase()) ||
      token.userId.toLowerCase().includes(searchTerm.toLowerCase())
  );

  return (
    <Box sx={{ p: 3 }}>
      <Box sx={{ mb: 3, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h5">Token Management</Typography>
        <Box sx={{ display: 'flex', gap: 2 }}>
          <TextField
            size="small"
            placeholder="Search tokens..."
            value={searchTerm}
            onChange={(e) => setSearchTerm(e.target.value)}
            InputProps={{
              startAdornment: <SearchIcon sx={{ mr: 1, color: 'action.active' }} />,
            }}
          />
          <Button
            variant="contained"
            color="primary"
            startIcon={<RefreshIcon />}
            onClick={() => fetchTokens()}
          >
            Refresh
          </Button>
        </Box>
      </Box>

      <Paper sx={{ width: '100%', overflow: 'hidden' }}>
        <Table>
          <TableHead>
            <TableRow>
              <TableCell>Token ID</TableCell>
              <TableCell>User ID</TableCell>
              <TableCell>Type</TableCell>
              <TableCell>Expires</TableCell>
              <TableCell>Status</TableCell>
              <TableCell>Actions</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {filteredTokens.map((token) => (
              <TableRow key={token.id}>
                <TableCell>{token.id}</TableCell>
                <TableCell>{token.userId}</TableCell>
                <TableCell>{token.type}</TableCell>
                <TableCell>{format(new Date(token.expiresAt), 'PPpp')}</TableCell>
                <TableCell>
                  <Chip
                    label={token.isRevoked ? 'Revoked' : 'Active'}
                    color={token.isRevoked ? 'error' : 'success'}
                    size="small"
                  />
                </TableCell>
                <TableCell>
                  <Box sx={{ display: 'flex', gap: 1 }}>
                    <Tooltip title="View Details">
                      <IconButton size="small" onClick={() => setSelectedToken(token)}>
                        <InfoIcon />
                      </IconButton>
                    </Tooltip>
                    <Tooltip title="Revoke Token">
                      <IconButton
                        size="small"
                        color="error"
                        onClick={() => setConfirmRevoke(token.id)}
                        disabled={token.isRevoked}
                      >
                        <DeleteIcon />
                      </IconButton>
                    </Tooltip>
                    <Tooltip title="Refresh Tokens">
                      <IconButton
                        size="small"
                        color="primary"
                        onClick={() => handleRefresh(token.userId)}
                      >
                        <RefreshIcon />
                      </IconButton>
                    </Tooltip>
                  </Box>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </Paper>

      {selectedToken && (
        <TokenDetails token={selectedToken} onClose={() => setSelectedToken(null)} />
      )}

      <Dialog open={!!confirmRevoke} onClose={() => setConfirmRevoke(null)}>
        <DialogTitle>Confirm Token Revocation</DialogTitle>
        <DialogContent>
          Are you sure you want to revoke this token? This action cannot be undone.
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setConfirmRevoke(null)}>Cancel</Button>
          <Button
            onClick={() => confirmRevoke && handleRevoke(confirmRevoke)}
            color="error"
            variant="contained"
          >
            Revoke
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  );
};

export default TokenManagement;