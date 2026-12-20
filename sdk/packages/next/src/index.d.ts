// SPDX-License-Identifier: Apache-2.0
import type { WebhookEvent } from '@polis-pub/sdk';
export const TAG_POSTS: 'polis:posts';
export const TAG_ALL: 'polis';
export function tagForPost(pageUrl: string): string;
export function tagsFor(event: WebhookEvent): string[];
export const OTHERS_REVALIDATE: 3600;
export function createPolisFetch(options?: { others?: number }): typeof fetch;
export const polisFetch: typeof fetch;
export function polisWebhook(options: {
  secret: string;
  onPublish?: (event: WebhookEvent) => any;
  onUpdate?: (event: WebhookEvent) => any;
  onUnpublish?: (event: WebhookEvent) => any;
  onPing?: (event: WebhookEvent) => any;
  revalidate?: boolean;
  seen?: (id: string) => boolean | Promise<boolean>;
}): (request: Request) => Promise<Response>;
export function polisPostRedirect(options: { polis: any | any[] }): (request: Request) => Response;
export function polisRefresh(options: { secret: string | undefined }): (request: Request) => Promise<Response>;
