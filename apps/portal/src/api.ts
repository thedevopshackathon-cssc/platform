import { createApi } from '@hackathon/api-client';

// One client for the whole portal. The session provider sets the CSRF token after login.
export const api = createApi();
