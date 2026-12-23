// =============================================================================
// polis social core — the widget's headless half
// =============================================================================
// Who the reader is (their site, their token), and what they may do from a
// page that is not their site: comment, follow, unfollow, connect, join. The
// comment/follow widget (widget.js) is a drawing over this; a developer's own
// interface (the polis SDK's social client) uses it directly. One
// implementation, so the two can never disagree about what a comment or a
// follow is.
//
// ⛔ Served from polis.pub and loaded with its integrity hash, never from a
// tenant's site. polis.pub serves it concatenated before widget.js.
//
// Events, dispatched on document (bubbling, composed): polis:comment-posted,
// polis:followed ({following: true|false}), polis:signed-in.
// =============================================================================
(function (root) {
  'use strict';

  var POLIS_PUB = 'https://polis.pub';
  var STORAGE_KEY = 'polis_widget';

  function emit(name, detail) {
    try {
      document.dispatchEvent(new CustomEvent(name, { detail: detail, bubbles: true, composed: true }));
    } catch (e) {}
  }

  // ── Token Management ─────────────────────────────────────────────────

  function checkForTokenInFragment() {
    var hash = window.location.hash;
    if (!hash) return null;
    var match = hash.match(/polis_widget_token=([^&]+)/);
    if (!match) return null;
    var token = decodeURIComponent(match[1]);
    // Clean fragment from URL
    var cleaned = hash.replace(/[#&]?polis_widget_token=[^&]*/, '');
    if (cleaned === '#' || cleaned === '') {
      history.replaceState(null, '', window.location.pathname + window.location.search);
    } else {
      history.replaceState(null, '', window.location.pathname + window.location.search + cleaned);
    }
    return token;
  }

  // ── RECOGNITION IS SHARED, AUTHORISATION IS NOT ─────────────────────
  //
  // Two cookies, and they are not the same kind of thing:
  //
  //   polis_instance      WHO you are — an instance URL, not a secret. Scoped
  //                       to .polis.pub on purpose, because recognising you on
  //                       a site you have never visited is the whole feature.
  //   polis_widget_token  WHAT YOU MAY DO — a 30-day bearer token that can
  //                       comment, follow and sign up as you. ⛔ NEVER shared
  //                       across tenants.
  //
  // The token used to carry .polis.pub too, which meant any tenant serving JS
  // could document.cookie-read a visiting user's bearer token. It is now scoped
  // to the origin that issued it.
  //
  // ⭐ WHY THIS COSTS LESS THAN IT LOOKS. The widget already has a state for
  // "I know who you are but I cannot act as you": `known`, which renders the
  // Connect button. Dropping the token from the shared jar moves a visitor from
  // `connected` to `known` on a tenant they have not connected to — a path that
  // already existed and is already rendered. Recognition still works with
  // localStorage unavailable, because polis_instance still does that job.
  //
  // The cost is one Connect per tenant, on first visit. That is the accepted
  // trade; the alternative is every tenant being able to read every visitor's
  // bearer token.
  var SHARED_COOKIE_DOMAIN = '.polis.pub';   // hosted is polis.pub-only by design
  var TOKEN_MAX_AGE = 30 * 24 * 60 * 60;     // ⚠️ MUST match widgetTokenDuration

  function sharedCookieOpts(maxAge) {
    return '; domain=' + SHARED_COOKIE_DOMAIN + '; path=/; max-age=' + maxAge +
      '; SameSite=Lax; Secure';
  }
  function originCookieOpts(maxAge) {
    return '; path=/; max-age=' + maxAge + '; SameSite=Lax; Secure';
  }
  function readCookie(name) {
    try {
      var m = document.cookie.match(new RegExp('(?:^|;\\s*)' + name + '=([^;]+)'));
      return m ? decodeURIComponent(m[1]) : '';
    } catch (e) { return ''; }
  }

  // retireSharedToken deletes an apex-scoped token from before tokens were
  // per-origin, keeping its value for THIS origin so the site the user is on
  // right now keeps working.
  //
  // ⛔ Without this the fix does nothing for existing visitors until the old
  // cookie expires — which it was set to do in a YEAR. The cookie is already
  // readable from here, so re-storing it on this origin gives away nothing that
  // was not already given away; what it removes is the free pass on every OTHER
  // tenant.
  function retireSharedToken() {
    var shared = readCookie('polis_widget_token');
    if (!shared) return '';
    try {
      document.cookie = 'polis_widget_token=' + sharedCookieOpts(0);
      document.cookie = 'polis_widget_token=' + encodeURIComponent(shared) +
        originCookieOpts(TOKEN_MAX_AGE);
    } catch (e) {}
    return shared;
  }

  function getStoredCredentials() {
    var migrated = retireSharedToken();
    try {
      var raw = localStorage.getItem(STORAGE_KEY);
      if (raw) {
        var parsed = JSON.parse(raw);
        if (parsed && !parsed.widget_token && migrated) parsed.widget_token = migrated;
        return parsed;
      }
    } catch (e) {}
    // Fallback for when localStorage is unavailable cross-origin. polis_instance
    // is shared, so recognition survives; the token is whatever THIS origin has.
    var instance = readCookie('polis_instance');
    if (!instance) return null;
    return {
      instance_url: instance,
      widget_token: readCookie('polis_widget_token') || migrated || undefined
    };
  }

  function storeCredentials(instanceUrl, token) {
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify({
        instance_url: instanceUrl,
        widget_token: token
      }));
    } catch (e) { /* localStorage unavailable */ }
    try {
      // Recognition: shared, so any tenant can greet you.
      document.cookie = 'polis_instance=' + encodeURIComponent(instanceUrl) +
        sharedCookieOpts(365 * 24 * 60 * 60);
      // ⛔ Authorisation: THIS ORIGIN ONLY. No domain= attribute.
      if (token) {
        document.cookie = 'polis_widget_token=' + encodeURIComponent(token) +
          originCookieOpts(TOKEN_MAX_AGE);
      }
    } catch (e) {}
  }

  function clearCredentials() {
    try { localStorage.removeItem(STORAGE_KEY); } catch (e) {}
    try {
      document.cookie = 'polis_instance=' + sharedCookieOpts(0);
      // Clear the token in BOTH scopes: this origin's, and any apex-scoped one
      // left over from before tokens were per-origin. Missing either leaves a
      // live bearer token behind on a sign-out.
      document.cookie = 'polis_widget_token=' + originCookieOpts(0);
      document.cookie = 'polis_widget_token=' + sharedCookieOpts(0);
    } catch (e) {}
  }

  // ── State Detection ──────────────────────────────────────────────────

  function detectState(authorDomain) {
    var creds = getStoredCredentials();
    if (!creds) return { state: 'unknown' };
    // Owner check first: instance domain matches author domain
    // Owner UI only renders an "Edit →" link — no API calls, no token needed
    if (creds.instance_url && authorDomain) {
      var instanceDomain = creds.instance_url.replace(/^https?:\/\//, '').replace(/\/$/, '');
      if (instanceDomain === authorDomain) {
        return { state: 'owner', instanceUrl: creds.instance_url, token: creds.widget_token || '' };
      }
    }
    if (!creds.widget_token) {
      return { state: 'known', instanceUrl: creds.instance_url };
    }
    return { state: 'connected', instanceUrl: creds.instance_url, token: creds.widget_token };
  }

  // ── Following Status ─────────────────────────────────────────────────

  function checkFollowingStatus(instanceUrl, authorDomain) {
    var cacheKey = 'polis_following_' + instanceUrl;
    try {
      var cached = sessionStorage.getItem(cacheKey);
      if (cached) {
        var data = JSON.parse(cached);
        return Promise.resolve(isFollowing(data, authorDomain));
      }
    } catch (e) {}

    return fetch(instanceUrl + '/content/pub.polis.core/follow/following.json')
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(function (data) {
        if (data) {
          try { sessionStorage.setItem(cacheKey, JSON.stringify(data)); } catch (e) {}
          return isFollowing(data, authorDomain);
        }
        return false;
      })
      .catch(function () { return false; });
  }

  function isFollowing(data, authorDomain) {
    if (!data || !data.following) return false;
    for (var i = 0; i < data.following.length; i++) {
      var url = data.following[i].url || '';
      if (url.indexOf(authorDomain) !== -1) return true;
    }
    return false;
  }

  // ── API Calls ────────────────────────────────────────────────────────
  //
  // ⭐ READER ACTIONS ARE /v1 OPERATIONS ON THE READER'S OWN SITE: the
  // comment is written and signed by the reader's site (comment.create), the
  // follow is the reader's site following the author (follow.create,
  // follow.delete). The token is the reader's own comment-and-follow
  // credential, bound to the page's origin by the site that issued it.
  //
  // Every answer is normalised to what the drawings read: {error: "…"} on a
  // failure (an expired or refused token says "invalid or expired"), the
  // operation's answer otherwise.

  function v1(instanceUrl, token, path, body) {
    return fetch(instanceUrl + path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'Authorization': 'Bearer ' + token },
      body: JSON.stringify(body)
    }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (data) {
        if (r.ok) return data || {};
        var msg = (data && data.error && (data.error.message || data.error)) || ('request failed (' + r.status + ')');
        if (r.status === 401 || r.status === 403) msg = 'invalid or expired widget token';
        return { error: String(msg), status: r.status };
      });
    });
  }

  function publishComment(instanceUrl, token, target, text) {
    return v1(instanceUrl, token, '/v1/content/comment', { in_reply_to: target, markdown: text })
      .then(function (resp) {
        if (!resp.error) emit('polis:comment-posted', { inReplyTo: target, site: instanceUrl, comment: resp });
        return resp;
      });
  }

  function authorURL(authorDomain) {
    return /^https?:\/\//.test(authorDomain) ? authorDomain : 'https://' + authorDomain;
  }

  function followAuthor(instanceUrl, token, authorDomain) {
    return v1(instanceUrl, token, '/v1/content/follow', { url: authorURL(authorDomain) })
      .then(function (resp) {
        if (!resp.error) {
          try { sessionStorage.removeItem('polis_following_' + instanceUrl); } catch (e) {}
          emit('polis:followed', { author: authorDomain, site: instanceUrl, following: true });
        }
        return resp;
      });
  }

  function unfollowAuthor(instanceUrl, token, authorDomain) {
    return v1(instanceUrl, token, '/v1/content/follow/actions/delete', { url: authorURL(authorDomain) })
      .then(function (resp) {
        if (!resp.error) {
          try { sessionStorage.removeItem('polis_following_' + instanceUrl); } catch (e) {}
          emit('polis:followed', { author: authorDomain, site: instanceUrl, following: false });
        }
        return resp;
      });
  }

  // connectURL is where a reader goes to connect their site to this page:
  // their own site asks them, then returns here with a token bound to this
  // page's origin. The author is named so a display website (a site's own
  // domain) can be checked against the author's authorisation.
  //
  // ⚠️ The reader's site refuses a return with any fragment but #comments (it
  // hands the token back in the fragment), so any other is dropped here.
  function connectURL(instanceUrl, returnUrl, author) {
    var at = String(returnUrl).split('#');
    returnUrl = at[0] + (at[1] === 'comments' ? '#comments' : '');
    return instanceUrl + '/api/widget/connect?return=' + encodeURIComponent(returnUrl) +
      (author ? '&author=' + encodeURIComponent(author) : '');
  }

  // signupURL is where a stranger makes their polis site: polis.pub's front
  // page, which makes nothing until they confirm their email, and then
  // follows the author and brings them back to returnUrl. (The inline signups
  // this replaced made a site before any confirmation, and are retired.)
  function signupURL(author, returnUrl) {
    var u = POLIS_PUB + '/';
    if (!author) return u;
    u += '?follow=' + encodeURIComponent(author);
    if (returnUrl) u += '&return=' + encodeURIComponent(returnUrl);
    return u;
  }

  // signIn takes a token handed back by a connect (in the page's fragment),
  // stores it with the reader's site, and says so.
  function signIn(instanceUrl) {
    var token = checkForTokenInFragment();
    if (!token) return null;
    storeCredentials(instanceUrl, token);
    emit('polis:signed-in', { site: instanceUrl });
    return token;
  }

  var core = {
    version: 1,
    checkForTokenInFragment: checkForTokenInFragment,
    getStoredCredentials: getStoredCredentials,
    storeCredentials: storeCredentials,
    clearCredentials: clearCredentials,
    detectState: detectState,
    checkFollowingStatus: checkFollowingStatus,
    isFollowing: isFollowing,
    publishComment: publishComment,
    followAuthor: followAuthor,
    unfollowAuthor: unfollowAuthor,
    signupURL: signupURL,
    connectURL: connectURL,
    signIn: signIn,
    emit: emit,
    readCookie: readCookie
  };
  root.PolisSocialCore = core;
  if (typeof module === 'object' && module && module.exports) module.exports = core;
})(typeof window !== 'undefined' ? window : globalThis);
