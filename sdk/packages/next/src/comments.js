// SPDX-License-Identifier: Apache-2.0
'use client';
// PolisComments: polis's reply and follow widget for one post, loaded from
// polis.pub with its integrity hash. Readers comment as their own polis site;
// the post's author blesses what they accept. Style it with CSS custom
// properties and ::part() (see @polis-pub/sdk's AGENTS.md), or build your own
// interface on `social` from @polis-pub/sdk instead.

import { createElement, useEffect, useRef } from 'react';
import { WIDGET_ORIGIN, WIDGET_VERSION, WIDGET_INTEGRITY } from '@polis-pub/sdk';

const SRC = WIDGET_ORIGIN + '/widget-' + WIDGET_VERSION + '.js';
let loading = null;

function loadWidget() {
  if (typeof window === 'undefined') return Promise.resolve(null);
  if (window.PolisWidget) return Promise.resolve(window.PolisWidget);
  if (!loading) {
    loading = new Promise((resolve, reject) => {
      const s = document.createElement('script');
      s.src = SRC;
      s.integrity = WIDGET_INTEGRITY;
      s.crossOrigin = 'anonymous';
      s.async = true;
      s.onload = () => resolve(window.PolisWidget);
      s.onerror = reject;
      document.head.appendChild(s);
    });
  }
  return loading;
}

/**
 * @param {{ author: string, post: string, className?: string }} props
 *   author: the polis site's domain (e.g. "vdibart.polis.pub");
 *   post: the post's signed source (post.source), which comments point at. Its page address (post.url)
 *   works too: polis turns it into the source.
 */
export function PolisComments({ author, post, className }) {
  const ref = useRef(null);
  useEffect(() => {
    let live = true;
    loadWidget().then((w) => { if (live && w && ref.current) w.mount(ref.current); }).catch(() => {});
    return () => { live = false; };
  }, [author, post]);
  return createElement('div', {
    ref, className, 'data-polis-widget': 'reply', 'data-author': author, 'data-post-url': post, 'data-page-type': 'post',
  });
}
