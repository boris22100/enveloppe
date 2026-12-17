<script lang="ts">
  import { countThreadAttachments, pickReplyTargetId } from './lib/threadHelpers';
  import { createUndoSendQueue, UNDO_SEND_DELAY_MS } from './lib/undoSend';
  import { createOutboxStore } from './lib/outbox';
  import { createDraftDebounceController } from './lib/draftDebounce';
  import { computeNextSelectionIndex, resolveMailShortcut } from './lib/keyboardShortcuts';
  import { onDestroy, onMount } from 'svelte';
  import { db, type CachedEmail } from './lib/db/cache';
  import {
    archiveEmail, bulkArchiveEmails, bulkDestroyEmails, bulkMoveEmails, bulkSetEmailKeyword, createMailbox, deleteMailbox, destroyEmail, emptyMailboxes, fetchEmailBody, fetchMailboxes, fetchMailboxEmails, fetchQuota, getMailboxSubtreeIds, getPrimaryAccountId, markMailboxesAsRead, parseRecipients, renameMailbox, ROLE_META, saveDraftEmail, setEmailKeyword, updateEmailMailbox,
    searchEmails, sendEmail, uploadAttachment, type Account, type Attachment, type DiskQuota, type Mailbox
  } from './lib/jmap/client';
  import { enableWebPush } from './lib/jmap/push';
  import { applyTheme, getSavedTheme, type ThemeMode } from './lib/theme';
  import { getAccountSignature } from './lib/signatures';
  import LoginPage from './components/LoginPage.svelte';
  import AccountModal from './components/AccountModal.svelte';
  import MailReader, { type ThreadMessageItem } from './components/MailReader.svelte';
  import SenderAvatar from './components/SenderAvatar.svelte';
  import ContextMenu from './components/ContextMenu.svelte';
  import ConfirmModal from './components/ConfirmModal.svelte';
  import ContactsView from './components/ContactsView.svelte';
  import CalendarView from './components/CalendarView.svelte';
  import SieveView from './components/SieveView.svelte';
  import SecurityView from './components/SecurityView.svelte';

  let themeMode = $state<ThemeMode>(getSavedTheme());
  $effect(() => {
    applyTheme(themeMode);
  });

  function cycleTheme() {
    themeMode = themeMode === 'bowiz' ? 'dark' : themeMode === 'dark' ? 'light' : 'bowiz';
  }

  let themeLabel = $derived(
    themeMode === 'bowiz' ? 'Thème : BoWiz' : themeMode === 'dark' ? 'Thème : Sombre' : 'Thème : Clair'
  );
  let themeIcon = $derived(
    themeMode === 'bowiz' ? '💠' : themeMode === 'dark' ? '🌙' : '☀️'
  );

  let appVersion = $state(typeof __APP_VERSION__ !== 'undefined' ? __APP_VERSION__ : '0.8.9');
  let accounts = $state<Account[]>([]);
  let loaded = $state(false);
  let activeAccountId = $state<string | null>(null);
  const savedTab = typeof localStorage !== 'undefined' ? localStorage.getItem('enveloppe_tab') : null;
  let activeTab = $state<'mail' | 'contacts' | 'calendar' | 'sieve' | 'security'>(
    (savedTab === 'mail' || savedTab === 'contacts' || savedTab === 'calendar' || savedTab === 'sieve' || savedTab === 'security') ? savedTab : 'mail'
  );
  let sievePrefill = $state<{ from?: string; subject?: string } | null>(null);
  const savedRail = typeof localStorage !== 'undefined' ? localStorage.getItem('enveloppe_rail_expanded') : null;
  let railExpanded = $state(savedRail === null ? true : savedRail === 'true');
  let mobileNavOpen = $state(false);
  let navExpanded = $derived(mobileNavOpen || railExpanded);

  let mailboxes = $state<Mailbox[]>([]);
  let activeMailboxId = $state<string | null>(null);
  let showFolders = $state(true);
  let quota = $state<DiskQuota | null>(null);

  let emails = $state<CachedEmail[]>([]);
  let serverSearchResults = $state<CachedEmail[] | null>(null);
  let searchingServer = $state(false);
  let searchQuery = $state('');
  let filterUnreadOnly = $state(false);
  let filterAttachmentsOnly = $state(false);
  let groupThreads = $state(true);

  let selectedEmail = $state<CachedEmail | null>(null);
  let activeBody = $state<{ jmapAccountId: string; html: string | null; text: string; attachments: Attachment[] } | null>(null);

  let showAccountModal = $state(false);
  let showComposer = $state(false);
  let composeTo = $state('');
  let composeSubject = $state('');
  let composeText = $state('');
  let composeFiles = $state<Attachment[]>([]);
  let composeDraftId = $state<string | null>(null);
  let draftStatus = $state('');
  let draftTimer: ReturnType<typeof setTimeout> | null = null;
  let selectedIds = $state<string[]>([]);
  let composeSuggestions = $derived.by<string[]>(() => {
    const seen = new Set<string>();
    for (const m of emails) {
      for (const f of m.from ?? []) {
        const addr = (f.email || '').trim();
        if (addr && addr.includes('@')) seen.add(addr);
      }
    }
    return Array.from(seen).slice(0, 30);
  });
  let draftsMailboxId = $derived(mailboxes.find((m) => m.role === 'drafts')?.id ?? '');
  let draftsCount = $derived.by(() => {
    const box = mailboxes.find((m) => m.role === 'drafts');
    if (activeMailboxId && draftsMailboxId && activeMailboxId === draftsMailboxId) {
      return emails.length;
    }
    return box?.totalEmails ?? box?.unreadEmails ?? 0;
  });
  let bulkMoveTarget = $state('');
  let uploading = $state(false);
  let statusToast = $state('');
  let batchBusy = $state(false);
  let draggedMail = $state<CachedEmail | null>(null);
  let dropTargetMailboxId = $state<string | null>(null);
  let sse: EventSource | null = null;

  let confirmDialog = $state<{
    title: string;
    message: string;
    confirmLabel: string;
    onConfirm: () => Promise<void>;
  } | null>(null);

  let activeAccount = $derived(accounts.find((a) => a.id === activeAccountId) ?? null);
  let activeMailbox = $derived(mailboxes.find((m) => m.id === activeMailboxId) ?? null);

  let searchTimer: ReturnType<typeof setTimeout> | null = null;

  async function runServerSearch() {
    if (!activeAccountId) return;
    const q = searchQuery.trim();
    if (!q && !filterUnreadOnly && !filterAttachmentsOnly) {
      serverSearchResults = null;
      searchingServer = false;
      return;
    }
    searchingServer = true;
    try {
      const list = await searchEmails(activeAccountId, {
        query: q || undefined,
        mailboxId: activeMailboxId,
        unreadOnly: filterUnreadOnly,
        hasAttachment: filterAttachmentsOnly,
        limit: 100
      });
      serverSearchResults = list.map((e: any) => ({
        uid: (activeAccountId ?? '') + ':' + e.id,
        accountId: activeAccountId ?? '',
        id: e.id,
        blobId: e.blobId,
        subject: e.subject || '(Sans objet)',
        from: e.from || [],
        to: e.to || [],
        cc: e.cc || [],
        receivedAt: e.receivedAt || '',
        preview: e.preview || '',
        isUnread: !(e.keywords && e.keywords['$seen']),
        isFlagged: Boolean(e.keywords && e.keywords['$flagged']),
        mailboxIds: e.mailboxIds || {}
      }));
    } catch {
      serverSearchResults = null;
    } finally {
      searchingServer = false;
    }
  }

  $effect(() => {
    const _q = searchQuery;
    const _u = filterUnreadOnly;
    const _a = filterAttachmentsOnly;
    const _m = activeMailboxId;
    const _acc = activeAccountId;
    if (searchTimer) clearTimeout(searchTimer);
    if (!_acc || (!_q.trim() && !_u && !_a)) {
      serverSearchResults = null;
      searchingServer = false;
      return;
    }
    searchTimer = setTimeout(() => {
      void runServerSearch();
    }, 280);
    return () => {
      if (searchTimer) clearTimeout(searchTimer);
    };
  });

  let filteredEmails = $derived.by(() => {
    const source = serverSearchResults ?? emails;
    const q = searchQuery.trim().toLowerCase();
    if (serverSearchResults) return source;
    return source.filter((m) => {
      if (filterUnreadOnly && !m.isUnread) return false;
      if (filterAttachmentsOnly && !m.hasAttachment) return false;
      if (!q) return true;
      const fromStr = (m.from ?? []).map((f) => (f.name || '') + ' ' + f.email).join(' ').toLowerCase();
      const subj = (m.subject || '').toLowerCase();
      const prev = (m.preview || '').toLowerCase();
      return fromStr.includes(q) || subj.includes(q) || prev.includes(q);
    });
  });

  interface MailListEntry {
    key: string;
    lead: CachedEmail;
    threadItems: CachedEmail[];
    unreadCount: number;
    hasAttachment: boolean;
    attachmentCount: number;
  }

  let displayedEntries = $derived.by<MailListEntry[]>(() => {
    if (!groupThreads) {
      return filteredEmails.map((m) => ({
        key: m.id,
        lead: m,
        threadItems: [m],
        unreadCount: m.isUnread ? 1 : 0,
        hasAttachment: Boolean(m.hasAttachment),
        attachmentCount: m.hasAttachment ? 1 : 0
      }));
    }
    const map = new Map<string, CachedEmail[]>();
    const order: string[] = [];
    for (const m of filteredEmails) {
      const tKey = m.threadId || m.id;
      if (!map.has(tKey)) {
        map.set(tKey, []);
        order.push(tKey);
      }
      map.get(tKey)!.push(m);
    }
    return order.map((tKey) => {
      const items = map.get(tKey)!;
      const lead = items[0];
      return {
        key: tKey,
        lead,
        threadItems: items,
        unreadCount: items.filter((x) => x.isUnread).length,
        hasAttachment: items.some((x) => Boolean(x.hasAttachment)),
        attachmentCount: countThreadAttachments(
          items.map((x) => ({ id: x.id, isUnread: x.isUnread, attachmentCount: x.hasAttachment ? 1 : 0 }))
        )
      };
    });
  });

  let replyTargetEmailId = $derived.by<string>(() => {
    if (!selectedEmail) return '';
    const tKey = selectedEmail.threadId || selectedEmail.id;
    const sameThread = emails.filter((m) => (m.threadId || m.id) === tKey);
    const meta = [...sameThread].reverse().map((m) => ({
      id: m.id,
      isUnread: m.isUnread,
      attachmentCount: m.hasAttachment ? 1 : 0
    }));
    return pickReplyTargetId(meta, selectedEmail.id);
  });

  let activeThreadMessages = $derived.by<ThreadMessageItem[]>(() => {
    if (!selectedEmail) return [];
    const tKey = selectedEmail.threadId || selectedEmail.id;
    const sameThread = emails.filter((m) => (m.threadId || m.id) === tKey);
    if (sameThread.length <= 1) return [];
    return [...sameThread].reverse().map((m) => ({
      id: m.id,
      fromLabel: m.from?.[0]?.name || m.from?.[0]?.email || 'Inconnu',
      receivedAt: m.receivedAt,
      preview: m.preview || '(Sans aperçu)',
      isUnread: m.isUnread
    }));
  });

  interface PendingSendItem {
    accountId: string;
    to: string;
    subject: string;
    text: string;
    files: Attachment[];
    draftId: string | null;
  }

  let undoSendBanner = $state<{ id: string; label: string } | null>(null);

  const offlineOutbox = createOutboxStore<PendingSendItem>();
  let isOffline = $state(typeof navigator !== 'undefined' ? !navigator.onLine : false);
  let outboxCount = $state(offlineOutbox.list().length);

  async function flushOfflineOutbox() {
    if (typeof navigator !== 'undefined' && !navigator.onLine) return;
    const res = await offlineOutbox.flush(async (entry) => {
      const p = entry.payload;
      await sendEmail(p.accountId, parseRecipients(p.to), p.subject, p.text, p.files, p.draftId);
    });
    outboxCount = res.remaining;
    if (res.processed > 0) {
      if (activeAccountId) mailboxes = await fetchMailboxes(activeAccountId);
      showToast(`${res.processed} message(s) en attente envoyé(s).`);
    }
  }

  $effect(() => {
    if (typeof window === 'undefined') return;
    const onOnline = () => {
      isOffline = false;
      void flushOfflineOutbox();
    };
    const onOffline = () => {
      isOffline = true;
    };
    window.addEventListener('online', onOnline);
    window.addEventListener('offline', onOffline);
    return () => {
      window.removeEventListener('online', onOnline);
      window.removeEventListener('offline', onOffline);
    };
  });

  const undoSendQueue = createUndoSendQueue<PendingSendItem>(async (item) => {
    undoSendBanner = null;
    if (typeof navigator !== 'undefined' && !navigator.onLine) {
      offlineOutbox.enqueue('send_email', item);
      outboxCount = offlineOutbox.list().length;
      showToast('Hors-ligne : message placé dans la boîte d’envoi.');
      return;
    }
    try {
      await sendEmail(item.accountId, parseRecipients(item.to), item.subject, item.text, item.files, item.draftId);
      mailboxes = await fetchMailboxes(item.accountId);
      showToast('Message envoyé.');
    } catch (err) {
      offlineOutbox.enqueue('send_email', item);
      outboxCount = offlineOutbox.list().length;
      // E7 : afficher la vraie raison du refus (notCreated, error…), pas un
      // message générique qui laisse croire à un simple problème réseau.
      showToast(err instanceof Error && err.message ? `Envoi refusé : ${err.message}` : 'Envoi impossible : message mis en file Outbox.');
    }
  }, UNDO_SEND_DELAY_MS);

  function cancelPendingSend() {
    if (!undoSendBanner) return;
    const pending = undoSendQueue.getPending();
    undoSendQueue.cancel(undoSendBanner.id);
    if (pending?.payload) {
      composeTo = pending.payload.to;
      composeSubject = pending.payload.subject;
      composeText = pending.payload.text;
      composeFiles = pending.payload.files;
      composeDraftId = pending.payload.draftId;
      showComposer = true;
    }
    undoSendBanner = null;
    showToast('Envoi annulé.');
  }

  function showToast(msg: string) {
    statusToast = msg;
    setTimeout(() => {
      if (statusToast === msg) statusToast = '';
    }, 4500);
  }

  function folderDisplayName(box: Mailbox | null): string {
    if (!box) return 'Messages';
    return (box.role && ROLE_META[box.role]?.label) || box.name;
  }

  $effect(() => {
    localStorage.setItem('enveloppe_tab', activeTab);
    localStorage.setItem('enveloppe_rail_expanded', String(railExpanded));
    if (activeAccountId) localStorage.setItem('enveloppe_account', activeAccountId);
    if (activeMailboxId) localStorage.setItem('enveloppe_mailbox', activeMailboxId);
  });

  async function loadVersion() {
    try {
      const res = await fetch('/api/version');
      if (res.ok) {
        const data = await res.json();
        if (typeof data?.version === 'string' && data.version.trim()) {
          appVersion = data.version.trim();
        }
      }
    } catch {}
  }

  async function loadAccounts() {
    await loadVersion();
    const res = await fetch('/api/accounts');
    accounts = await res.json();
    loaded = true;
    if (accounts.length && !activeAccountId) {
      const savedAcc = localStorage.getItem('enveloppe_account');
      const target = accounts.find((a) => a.id === savedAcc) ?? accounts[0];
      selectAccount(target.id);
    }
  }

  function connectRealtime(id: string) {
    sse?.close();
    sse = new EventSource('/api/jmap/' + id + '/events');
    sse.addEventListener('state', async () => {
      if (activeAccountId === id && activeTab === 'mail' && activeMailboxId) {
        mailboxes = await fetchMailboxes(id);
        await loadFolderEmails(id, activeMailboxId);
      }
    });
  }

  async function selectAccount(id: string) {
    activeAccountId = id;
    selectedEmail = null;
    activeBody = null;
    connectRealtime(id);
    mailboxes = await fetchMailboxes(id);
    quota = await fetchQuota(id);
    const savedBox = localStorage.getItem('enveloppe_mailbox');
    const targetBox = mailboxes.find((m) => m.id === savedBox) ?? mailboxes.find((m) => m.role === 'inbox') ?? mailboxes[0];
    if (targetBox) await selectMailbox(targetBox.id);
  }

  async function selectMailbox(mailboxId: string) {
    if (!activeAccountId) return;
    activeMailboxId = mailboxId;
    selectedEmail = null;
    activeBody = null;
    await loadFolderEmails(activeAccountId, mailboxId);
  }

  async function loadFolderEmails(accountId: string, mailboxId: string) {
    const list = await fetchMailboxEmails(accountId, mailboxId);
    emails = list.map((e: any) => ({
      uid: accountId + ':' + e.id,
      accountId,
      id: e.id,
      threadId: e.threadId,
      blobId: e.blobId,
      subject: e.subject,
      from: e.from ?? [],
      to: e.to ?? [],
      cc: e.cc ?? [],
      receivedAt: e.receivedAt,
      preview: e.preview,
      keywords: e.keywords ?? {},
      isUnread: !e.keywords?.['$seen'],
      hasAttachment: Boolean(e.hasAttachment)
    }));
  }

  let showShortcutsModal = $state(false);
  let searchInputEl = $state<HTMLInputElement | null>(null);

  async function resumeDraft(mail: CachedEmail) {
    const body = await fetchEmailBody(mail.accountId, mail.id);
    composeTo = (body.to ?? []).map((a) => (a.name ? `${a.name} <${a.email}>` : a.email)).join(', ');
    composeSubject = mail.subject || '';
    composeText = body.text || '';
    composeFiles = body.attachments ?? [];
    composeDraftId = mail.id;
    draftStatus = 'Enregistré';
    showComposer = true;
  }

  async function openEmail(mail: CachedEmail) {
    const isDraft = Boolean(mail.keywords?.['$draft']) || mailboxes.find((m) => m.id === activeMailboxId)?.role === 'drafts';
    if (isDraft) {
      await resumeDraft(mail);
      return;
    }
    const body = await fetchEmailBody(mail.accountId, mail.id);
    const wasUnread = mail.isUnread;
    selectedEmail = mail;
    mail.isUnread = false;
    if (mail.keywords) mail.keywords['$seen'] = true;
    activeBody = body;
    if (wasUnread && activeAccountId) {
      mailboxes = await fetchMailboxes(activeAccountId);
    }
  }

  
  $effect(() => {
    if (typeof window === 'undefined') return;
    const handler = (ev: Event) => {
      const detail = (ev as CustomEvent<{ email?: string; name?: string }>).detail;
      if (detail?.email) openNewComposerTo(detail.email, detail.name);
    };
    window.addEventListener('enveloppe:compose', handler);
    return () => window.removeEventListener('enveloppe:compose', handler);
  });

  function openNewComposerTo(email: string, name?: string) {
    const sig = getAccountSignature(activeAccountId);
    composeTo = name ? `${name} <${email}>` : email;
    composeSubject = '';
    composeText = sig ? '\n\n' + sig : '';
    composeFiles = [];
    activeTab = 'mail';
    showComposer = true;
  }

  function openNewComposer() {
    const sig = getAccountSignature(activeAccountId);
    composeTo = '';
    composeSubject = '';
    composeText = sig ? '\n\n' + sig : '';
    composeFiles = [];
    showComposer = true;
  }

  function formatQuotedBody(): string {
    const raw = (activeBody?.text || selectedEmail?.preview || '').trim();
    const quoted = raw
      .split('\n')
      .map((line) => '> ' + line)
      .join('\n');
    const who = selectedEmail?.from?.[0]?.email || selectedEmail?.from?.[0]?.name || '';
    const dateStr = selectedEmail?.receivedAt
      ? new Date(selectedEmail.receivedAt).toLocaleString('fr-FR', { dateStyle: 'medium', timeStyle: 'short' })
      : '';
    const sig = getAccountSignature(activeAccountId);
    const sigBlock = sig ? '\n\n' + sig : '';
    return sigBlock + '\n\n--- Le ' + dateStr + ', ' + who + ' a écrit :\n' + quoted;
  }

  function startReply(all = false) {
    if (!selectedEmail) return;
    const sender = selectedEmail.from?.[0]?.email || '';
    // E8 : « Répondre à tous » reprend l'expéditeur + To et Cc du message
    // original, en excluant les identités de l'utilisateur (sinon on
    // s'adressait le mail à soi-même).
    const mine = new Set(
      [activeAccount?.username, activeAccount?.label]
        .filter((v): v is string => Boolean(v))
        .map((v) => v.trim().toLowerCase())
    );
    const isMine = (addr?: string) => {
      const email = (addr || '').trim().toLowerCase();
      if (!email) return false;
      if (mine.has(email)) return true;
      for (const m of mine) {
        if (m.includes('@') && email.includes('@') && email === m) return true;
      }
      return false;
    };
    const everyone: string[] = [];
    const push = (addr?: string) => {
      const email = (addr || '').trim();
      if (!email || isMine(email) || everyone.some((e) => e.toLowerCase() === email.toLowerCase())) return;
      everyone.push(email);
    };
    push(sender);
    if (all) {
      for (const a of selectedEmail.to ?? []) push(a.email);
      for (const a of selectedEmail.cc ?? []) push(a.email);
    }
    composeTo = everyone.join(', ');
    const baseSubj = selectedEmail.subject || '(Sans objet)';
    composeSubject = /^re:/i.test(baseSubj) ? baseSubj : 'Re: ' + baseSubj;
    composeText = formatQuotedBody();
    composeFiles = [];
    showComposer = true;
  }

  function startForward() {
    if (!selectedEmail) return;
    composeTo = '';
    const baseSubj = selectedEmail.subject || '(Sans objet)';
    composeSubject = /^fwd?:/i.test(baseSubj) ? baseSubj : 'Fwd: ' + baseSubj;
    composeText = formatQuotedBody();
    composeFiles = [];
    showComposer = true;
  }

  function handleMailDragStart(e: DragEvent, mail: CachedEmail) {
    draggedMail = mail;
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = 'move';
      e.dataTransfer.setData('text/plain', mail.id);
    }
  }

  function handleMailDragEnd() {
    draggedMail = null;
    dropTargetMailboxId = null;
  }

  async function handleDropOnMailbox(e: DragEvent, targetBox: Mailbox) {
    e.preventDefault();
    const mail = draggedMail;
    draggedMail = null;
    dropTargetMailboxId = null;
    if (!mail || !activeAccountId) return;
    if (activeMailboxId && activeMailboxId === targetBox.id) return;
    try {
      await updateEmailMailbox(activeAccountId, mail.id, targetBox.id);
      emails = emails.filter((item) => item.id !== mail.id);
      if (selectedEmail?.id === mail.id) {
        selectedEmail = null;
        activeBody = null;
      }
      mailboxes = await fetchMailboxes(activeAccountId);
      showToast('Déplacé vers « ' + folderDisplayName(targetBox) + ' ».');
    } catch (err: any) {
      showToast(err?.message || 'Échec du déplacement du message.');
    }
  }

  async function handleArchive(mail: CachedEmail) {
    if (!activeMailboxId || !activeAccountId) return;
    const archiveBox = mailboxes.find((m) => m.role === 'archive');
    emails = emails.filter((e) => e.id !== mail.id);
    if (selectedEmail?.id === mail.id) { selectedEmail = null; activeBody = null; }
    await archiveEmail(mail.accountId, mail.id, activeMailboxId, archiveBox?.id);
    mailboxes = await fetchMailboxes(activeAccountId);
  }

  function requestDeleteMail(mail: CachedEmail) {
    if (!activeAccountId) return;
    const accId = activeAccountId;
    const trash = mailboxes.find((b) => b.role === 'trash');
    const permanent = !trash || activeMailboxId === trash.id;
    const label = mail.subject || '(Sans objet)';

    confirmDialog = {
      title: permanent ? 'Supprimer définitivement le message' : 'Déplacer vers la corbeille',
      message: permanent
        ? 'Voulez-vous vraiment supprimer définitivement « ' + label + ' » ? Cette action est irréversible.'
        : 'Voulez-vous vraiment déplacer « ' + label + ' » dans la corbeille ?',
      confirmLabel: permanent ? 'Supprimer définitivement' : 'Mettre à la corbeille',
      onConfirm: async () => {
        if (permanent) await destroyEmail(accId, mail.id);
        else await updateEmailMailbox(accId, mail.id, trash!.id);
        confirmDialog = null;
        if (selectedEmail?.id === mail.id) { selectedEmail = null; activeBody = null; }
        mailboxes = await fetchMailboxes(accId);
        quota = await fetchQuota(accId);
        if (activeMailboxId) await loadFolderEmails(accId, activeMailboxId);
      }
    };
  }

  async function handleMarkMailboxRead(box: Mailbox) {
    if (!activeAccountId || batchBusy) return;
    const accId = activeAccountId;
    batchBusy = true;
    try {
      const ids = getMailboxSubtreeIds(mailboxes, box.id);
      const count = await markMailboxesAsRead(accId, ids);
      mailboxes = await fetchMailboxes(accId);
      if (activeMailboxId && ids.includes(activeMailboxId)) {
        await loadFolderEmails(accId, activeMailboxId);
      }
      showToast(count > 0 ? count + ' message(s) marqué(s) comme lu(s) dans « ' + folderDisplayName(box) + ' ».' : 'Aucun message non lu dans « ' + folderDisplayName(box) + ' ».');
    } finally {
      batchBusy = false;
    }
  }

  function requestEmptyMailbox(box: Mailbox) {
    if (!activeAccountId) return;
    const accId = activeAccountId;
    const isTrash = box.role === 'trash';
    const isJunk = box.role === 'junk';
    const ids = getMailboxSubtreeIds(mailboxes, box.id);

    confirmDialog = {
      title: isTrash ? 'Vider la corbeille' : isJunk ? 'Supprimer les indésirables' : 'Vider « ' + box.name + ' »',
      message: isTrash
        ? 'Voulez-vous vraiment supprimer définitivement tous les messages de la corbeille (et de ses sous-dossiers) ? Cette action est irréversible.'
        : isJunk
          ? 'Voulez-vous vraiment supprimer définitivement tous les messages indésirables ? Cette action est irréversible.'
          : 'Voulez-vous vraiment supprimer définitivement tous les messages de « ' + box.name + ' » ? Cette action est irréversible.',
      confirmLabel: isTrash ? 'Vider la corbeille' : isJunk ? 'Supprimer les indésirables' : 'Supprimer tout',
      onConfirm: async () => {
        const count = await emptyMailboxes(accId, ids);
        confirmDialog = null;
        if (activeMailboxId && ids.includes(activeMailboxId)) {
          selectedEmail = null;
          activeBody = null;
          await loadFolderEmails(accId, activeMailboxId);
        }
        mailboxes = await fetchMailboxes(accId);
        quota = await fetchQuota(accId);
        showToast(count > 0 ? count + ' message(s) supprimé(s) définitivement.' : 'Ce dossier était déjà vide.');
      }
    };
  }

  function requestDeleteFolder(box: Mailbox) {
    if (!activeAccountId || box.role) return;
    const accId = activeAccountId;
    confirmDialog = {
      title: 'Supprimer le dossier',
      message: 'Voulez-vous vraiment supprimer le dossier « ' + box.name + ' » ?',
      confirmLabel: 'Supprimer le dossier',
      onConfirm: async () => {
        await deleteMailbox(accId, box.id);
        confirmDialog = null;
        mailboxes = await fetchMailboxes(accId);
        if (activeMailboxId === box.id) {
          const fallback = mailboxes.find((m) => m.role === 'inbox') ?? mailboxes[0];
          if (fallback) await selectMailbox(fallback.id);
          else { activeMailboxId = null; emails = []; selectedEmail = null; activeBody = null; }
        }
        showToast('Dossier « ' + box.name + ' » supprimé.');
      }
    };
  }

  async function handleLogout() {
    if (!activeAccountId) return;
    const idToRemove = activeAccountId;
    sse?.close();
    await fetch('/api/accounts/' + idToRemove, { method: 'DELETE' });
    await db.emails.where('accountId').equals(idToRemove).delete();
    localStorage.removeItem('enveloppe_account');
    localStorage.removeItem('enveloppe_mailbox');
    localStorage.removeItem('enveloppe_tab');
    activeTab = 'mail';
    activeAccountId = null;
    selectedEmail = null;
    activeBody = null;
    mailboxes = [];
    emails = [];
    await loadAccounts();
  }

  async function handleEnablePush() {
    if (!activeAccountId) return;
    try {
      showToast(await enableWebPush(activeAccountId));
    } catch (err: any) {
      showToast(err.message);
    }
  }

  function removeComposeFile(index: number) {
    composeFiles = composeFiles.filter((_, idx) => idx !== index);
  }

  async function handleFileUpload(e: Event) {
    const files = (e.target as HTMLInputElement).files;
    if (!files || !activeAccountId) return;
    uploading = true;
    try {
      for (const f of Array.from(files)) {
        composeFiles = [...composeFiles, await uploadAttachment(activeAccountId, f)];
      }
      (e.target as HTMLInputElement).value = '';
    } finally { uploading = false; }
  }

  async function uploadInlineImage(file: File) {
    if (!activeAccountId) return;
    uploading = true;
    try {
      const uploaded = await uploadAttachment(activeAccountId, file);
      const cid = `inline-${Date.now()}-${Math.random().toString(36).slice(2, 8)}@enveloppe`;
      composeFiles = [...composeFiles, { ...uploaded, cid, disposition: 'inline' }];
      showToast('Image inline ajoutée.');
    } finally { uploading = false; }
  }

  async function handleInlineImageUpload(e: Event) {
    const files = (e.target as HTMLInputElement).files;
    if (!files) return;
    for (const f of Array.from(files)) {
      if (f.type.startsWith('image/')) await uploadInlineImage(f);
    }
    (e.target as HTMLInputElement).value = '';
  }

  async function handleComposePaste(e: ClipboardEvent) {
    const items = e.clipboardData?.items;
    if (!items) return;
    for (const item of Array.from(items)) {
      if (item.type.startsWith('image/')) {
        const file = item.getAsFile();
        if (file) {
          e.preventDefault();
          await uploadInlineImage(file);
        }
      }
    }
  }

  function closeComposer() {
    if (draftTimer) { clearTimeout(draftTimer); draftTimer = null; }
    showComposer = false;
    composeDraftId = null;
    draftStatus = '';
  }

  async function handleDeleteDraft() {
    if (!activeAccountId || !composeDraftId) return;
    if (draftTimer) { clearTimeout(draftTimer); draftTimer = null; }
    const idToDelete = composeDraftId;
    await destroyEmail(activeAccountId, idToDelete);
    await db.emails.delete(idToDelete);
    emails = emails.filter((m) => m.id !== idToDelete);
    composeTo = composeSubject = composeText = '';
    composeFiles = [];
    composeDraftId = null;
    draftStatus = '';
    showComposer = false;
    if (activeAccountId) mailboxes = await fetchMailboxes(activeAccountId);
    showToast('Brouillon supprimé.');
  }

  $effect(() => {
    const open = showComposer;
    const acc = activeAccountId;
    const to = composeTo;
    const subj = composeSubject;
    const body = composeText;
    const files = composeFiles;
    if (draftTimer) { clearTimeout(draftTimer); draftTimer = null; }
    if (!open || !acc || (!to.trim() && !subj.trim() && !body.trim() && files.length === 0)) return;
    draftTimer = setTimeout(async () => {
      try {
        draftStatus = 'Enregistrement...';
        const savedId = await saveDraftEmail(acc, {
          draftId: composeDraftId,
          to: parseRecipients(to),
          subject: subj,
          textBody: body,
          attachments: files
        });
        if (savedId) composeDraftId = savedId;
        mailboxes = await fetchMailboxes(acc);
        draftStatus = 'Brouillon enregistré';
      } catch {
        draftStatus = '';
      }
    }, 2000);
    return () => {
      if (draftTimer) { clearTimeout(draftTimer); draftTimer = null; }
    };
  });

  async function handleSend(e: Event) {
    e.preventDefault();
    if (!activeAccountId) return;
    if (draftTimer) { clearTimeout(draftTimer); draftTimer = null; }
    const jobId = `send-${Date.now()}`;
    const payload: PendingSendItem = {
      accountId: activeAccountId,
      to: composeTo,
      subject: composeSubject,
      text: composeText,
      files: composeFiles,
      draftId: composeDraftId
    };
    undoSendQueue.schedule(jobId, payload);
    undoSendBanner = { id: jobId, label: `Envoi vers ${composeTo || 'destinataire'} dans 5 s…` };
    composeTo = composeSubject = composeText = '';
    composeFiles = [];
    composeDraftId = null;
    draftStatus = '';
    showComposer = false;
  }

  function toggleSelectMail(id: string) {
    selectedIds = selectedIds.includes(id)
      ? selectedIds.filter((x) => x !== id)
      : [...selectedIds, id];
  }

  function toggleSelectAll() {
    const visibleIds = displayedEntries.map((e) => e.lead.id);
    if (visibleIds.length && visibleIds.every((id) => selectedIds.includes(id))) {
      selectedIds = [];
    } else {
      selectedIds = visibleIds;
    }
  }

  async function handleBulkRead() {
    if (!activeAccountId || !selectedIds.length || batchBusy) return;
    batchBusy = true;
    try {
      await bulkSetEmailKeyword(activeAccountId, selectedIds, '$seen', true);
      for (const id of selectedIds) await db.emails.update(id, { isUnread: false });
      emails = emails.map((m) => (selectedIds.includes(m.id) ? { ...m, isUnread: false } : m));
      showToast(`${selectedIds.length} message(s) marqué(s) lu(s).`);
      selectedIds = [];
    } finally { batchBusy = false; }
  }

  async function handleBulkArchive() {
    if (!activeAccountId || !activeMailboxId || !selectedIds.length || batchBusy) return;
    batchBusy = true;
    try {
      const archiveBox = mailboxes.find((m) => m.role === 'archive');
      await bulkArchiveEmails(activeAccountId, selectedIds, activeMailboxId, archiveBox?.id);
      await db.emails.bulkDelete(selectedIds);
      emails = emails.filter((m) => !selectedIds.includes(m.id));
      if (selectedEmail && selectedIds.includes(selectedEmail.id)) selectedEmail = null;
      showToast(`${selectedIds.length} message(s) archivé(s).`);
      selectedIds = [];
    } finally { batchBusy = false; }
  }

  async function handleBulkMove() {
    if (!activeAccountId || !bulkMoveTarget || !selectedIds.length || batchBusy) return;
    batchBusy = true;
    try {
      await bulkMoveEmails(activeAccountId, selectedIds, bulkMoveTarget);
      await db.emails.bulkDelete(selectedIds);
      emails = emails.filter((m) => !selectedIds.includes(m.id));
      if (selectedEmail && selectedIds.includes(selectedEmail.id)) selectedEmail = null;
      showToast(`${selectedIds.length} message(s) déplacé(s).`);
      selectedIds = [];
      bulkMoveTarget = '';
    } finally { batchBusy = false; }
  }

  async function handleBulkDelete() {
    if (!activeAccountId || !selectedIds.length || batchBusy) return;
    batchBusy = true;
    try {
      const trashBox = mailboxes.find((m) => m.role === 'trash');
      if (trashBox && activeMailboxId !== trashBox.id) {
        await bulkMoveEmails(activeAccountId, selectedIds, trashBox.id);
      } else {
        await bulkDestroyEmails(activeAccountId, selectedIds);
      }
      await db.emails.bulkDelete(selectedIds);
      emails = emails.filter((m) => !selectedIds.includes(m.id));
      if (selectedEmail && selectedIds.includes(selectedEmail.id)) selectedEmail = null;
      showToast(`${selectedIds.length} message(s) supprimé(s).`);
      selectedIds = [];
    } finally { batchBusy = false; }
  }
  const draftDebounce = createDraftDebounceController(() => {
    draftStatus = 'Enregistré';
  });

  $effect(() => {
    if (!showComposer || !activeAccountId) {
      draftDebounce.cancel();
      return;
    }
    const fields = { to: composeTo, subject: composeSubject, text: composeText };
    const nextPhase = draftDebounce.schedule(fields, true);
    if (nextPhase === 'saving') {
      draftStatus = 'Sauvegarde…';
    }
    return () => draftDebounce.cancel();
  });
  function selectRelativeMail(delta: 1 | -1) {
    const list = serverSearchResults ?? emails;
    if (!list.length) return;
    const curIdx = selectedEmail ? list.findIndex((m) => m.id === selectedEmail!.id) : -1;
    const nextIdx = computeNextSelectionIndex(list.length, curIdx, delta);
    const target = nextIdx >= 0 ? list[nextIdx] : undefined;
    if (target) openEmail(target);
  }

  function handleKeydown(e: KeyboardEvent) {
    const isEditable =
      e.target instanceof HTMLInputElement ||
      e.target instanceof HTMLTextAreaElement ||
      e.target instanceof HTMLSelectElement;

    const action = resolveMailShortcut(
      { key: e.key, shiftKey: e.shiftKey },
      {
        activeTab,
        isEditableTarget: isEditable,
        showShortcutsModal,
        hasBlockedModal: Boolean(confirmDialog || showComposer || showAccountModal),
        hasSelectedEmail: Boolean(selectedEmail)
      }
    );

    if (!action) return;
    e.preventDefault();

    switch (action.type) {
      case 'toggle-help':
        showShortcutsModal = !showShortcutsModal;
        break;
      case 'close-help':
        showShortcutsModal = false;
        break;
      case 'focus-search':
        searchInputEl?.focus();
        break;
      case 'select-next':
        selectRelativeMail(1);
        break;
      case 'select-prev':
        selectRelativeMail(-1);
        break;
      case 'compose':
        openNewComposer();
        break;
      case 'archive':
        if (selectedEmail) handleArchive(selectedEmail);
        break;
      case 'reply':
        if (selectedEmail) startReply(action.all);
        break;
      case 'reply-all':
        if (selectedEmail) startReply(true);
        break;
      case 'forward':
        if (selectedEmail) startForward();
        break;
      case 'delete':
        if (selectedEmail) requestDeleteMail(selectedEmail);
        break;
    }
  }


  onMount(loadAccounts);
  onDestroy(() => sse?.close());

  let ctxMenu = $state<{ x: number; y: number; type: 'mail' | 'mailbox'; mail?: CachedEmail; mailbox?: Mailbox } | null>(null);

  if (typeof navigator !== 'undefined' && navigator.storage?.persist) {
    navigator.storage.persist().catch(() => {});
  }

  async function handleContextAction(action: string, payload?: any) {
    if (!activeAccountId || !ctxMenu) return;
    const accId = activeAccountId;
    if (ctxMenu.type === 'mail' && ctxMenu.mail) {
      const m = ctxMenu.mail;
      if (action === 'archive') {
        const arch = mailboxes.find((b) => b.role === 'archive');
        if (arch) await updateEmailMailbox(accId, m.id, arch.id);
      } else if (action === 'delete') {
        requestDeleteMail(m);
        return;
      } else if (action === 'spam') {
        const junk = mailboxes.find((b) => b.role === 'junk');
        if (junk) await updateEmailMailbox(accId, m.id, junk.id);
      } else if (action === 'move' && payload) {
        await updateEmailMailbox(accId, m.id, payload);
      } else if (action === 'toggleRead') {
        const currentlySeen = m.keywords ? !!m.keywords['$seen'] : !m.isUnread;
        await setEmailKeyword(accId, m.id, '$seen', !currentlySeen);
      } else if (action === 'toggleStar') {
        await setEmailKeyword(accId, m.id, '$flagged', !m.keywords?.['$flagged']);
      } else if (action === 'downloadEml' && m.blobId) {
        const jmapAccId = await getPrimaryAccountId(accId);
        window.open('/api/jmap/' + accId + '/download/' + encodeURIComponent(jmapAccId) + '/' + encodeURIComponent(m.blobId) + '/' + encodeURIComponent((m.subject || 'message') + '.eml') + '?type=message%2Frfc822', '_blank');
        return;
      } else if (action === 'print') {
        await openEmail(m);
        setTimeout(() => window.print(), 300);
        return;
      } else if (action === 'createFilter') {
        sievePrefill = { from: m.from?.[0]?.email || '', subject: m.subject || '' };
        activeTab = 'sieve';
        return;
      }
      mailboxes = await fetchMailboxes(accId);
      if (activeMailboxId) await loadFolderEmails(accId, activeMailboxId);
    } else if (ctxMenu.type === 'mailbox' && ctxMenu.mailbox) {
      const box = ctxMenu.mailbox;
      if (action === 'markRead') {
        await handleMarkMailboxRead(box);
      } else if (action === 'emptyJunk' || action === 'emptyTrash') {
        requestEmptyMailbox(box);
      } else if (action === 'newSubfolder') {
        const name = prompt('Nom du sous-dossier dans « ' + folderDisplayName(box) + ' » :');
        if (name?.trim()) { await createMailbox(accId, name.trim(), box.id); mailboxes = await fetchMailboxes(accId); }
      } else if (action === 'renameFolder') {
        const name = prompt('Nouveau nom du dossier :', box.name);
        if (name?.trim()) { await renameMailbox(accId, box.id, name.trim()); mailboxes = await fetchMailboxes(accId); }
      } else if (action === 'deleteFolder') {
        requestDeleteFolder(box);
      }
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

{#if statusToast}
  <div role="status" class="env-card env-accent-text fixed bottom-5 right-5 z-50 rounded-lg border px-4 py-3 text-sm font-medium shadow-xl">
    {statusToast}
  </div>
{/if}

{#if !loaded}
  <div class="env-app env-muted flex h-screen items-center justify-center text-sm">Chargement...</div>
{:else if accounts.length === 0}
  <LoginPage onLoggedIn={loadAccounts} />
{:else}
  <div class="env-app flex h-screen w-screen overflow-hidden">
    <!-- Fond sombre mobile pour fermer le tiroir -->
    {#if mobileNavOpen}
      <button
        type="button"
        aria-label="Fermer le menu"
        onclick={() => (mobileNavOpen = false)}
        class="fixed inset-0 z-30 bg-black/50 md:hidden"
      ></button>
    {/if}

    <!-- Barre latérale style AdGuard Home 1.0 (tiroir fixe compact sur mobile) -->
    <aside aria-label="Navigation principale" class="env-sidebar fixed inset-y-0 left-0 z-40 flex w-56 max-w-[78vw] shrink-0 flex-col justify-between border-r transition-transform duration-150 md:static md:z-auto md:max-w-none md:translate-x-0 md:transition-all {mobileNavOpen ? 'translate-x-0' : '-translate-x-full'} {railExpanded ? 'md:w-64' : 'md:w-16'}">
      <div class="flex min-h-0 flex-1 flex-col overflow-y-auto">
        <!-- En-tête marque + bascule -->
        <div class="env-border flex h-14 shrink-0 items-center justify-between border-b px-3.5">
          {#if navExpanded}
            <div class="flex items-center gap-2.5">
              <div class="flex items-baseline gap-1.5 leading-tight">
                <span class="env-text text-sm font-bold tracking-tight">enveloppe</span>
                <span class="env-faint text-xs font-normal">jmap</span>
                <span class="env-faint text-[11px] font-mono opacity-75">v{appVersion}</span>
              </div>
            </div>
          {/if}
          <button
            type="button"
            onclick={() => (railExpanded = !railExpanded)}
            aria-expanded={railExpanded}
            title={railExpanded ? 'Rétracter le menu' : 'Déplier le menu'}
            class="env-muted env-hover hidden h-8 w-8 items-center justify-center rounded-lg text-sm md:flex {railExpanded ? '' : 'mx-auto'}"
          >
            {railExpanded ? '«' : '»'}
          </button>
          <button
            type="button"
            onclick={() => (mobileNavOpen = false)}
            aria-label="Fermer le menu"
            class="env-muted env-hover flex h-8 w-8 items-center justify-center rounded-lg text-sm md:hidden"
          >✕</button>
        </div>

        <!-- Sélecteur de comptes -->
        <div class="env-border border-b p-2.5 {navExpanded ? 'space-y-1' : 'flex flex-col items-center gap-1.5'}">
          {#each accounts as acc}
            <button
              type="button"
              onclick={() => { selectAccount(acc.id); mobileNavOpen = false; }}
              aria-current={activeAccountId === acc.id ? 'true' : undefined}
              title="{acc.label} ({acc.host})"
              class="flex items-center gap-2.5 rounded-lg text-sm transition-colors {navExpanded ? 'w-full px-2.5 py-1.5 text-left' : 'h-9 w-9 justify-center'} {activeAccountId === acc.id ? 'env-active env-accent-text font-semibold' : 'env-muted env-hover'}"
            >
              <span class="flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-[11px] font-bold" style="background-color: {acc.color}; color: #08101A;">
                {acc.label.slice(0, 2).toUpperCase()}
              </span>
              {#if navExpanded}
                <span class="truncate">{acc.label}</span>
              {/if}
            </button>
          {/each}
          <button
            type="button"
            onclick={() => { showAccountModal = true; mobileNavOpen = false; }}
            title="Ajouter un compte"
            class="env-muted env-hover flex items-center gap-2.5 rounded-lg text-xs font-medium {navExpanded ? 'w-full px-2.5 py-1.5' : 'h-8 w-8 justify-center'}"
          >
            <span>+</span>
            {#if navExpanded}<span>Ajouter un compte</span>{/if}
          </button>
        </div>

        <!-- Menu principal (style AdGuard 1.0) -->
        <nav aria-label="Sections principales" class="space-y-0.5 p-2.5 {navExpanded ? '' : 'flex flex-col items-center'}">
          <button type="button" onclick={() => { activeTab = 'mail'; mobileNavOpen = false; }} aria-current={activeTab === 'mail' ? 'page' : undefined} title="Messagerie" class="flex items-center gap-3 rounded-lg text-sm {navExpanded ? 'w-full px-3 py-2' : 'h-9 w-9 justify-center'} {activeTab === 'mail' ? 'env-accent-text env-active font-semibold' : 'env-muted env-hover'}">
            <span>✉️</span>{#if navExpanded}<span>Messagerie</span>{/if}
          </button>

          <!-- Sous-arborescence Dossiers intégrée à la sidebar quand Messagerie est actif et déplié -->
          {#if activeTab === 'mail' && navExpanded && showFolders}
            <div class="space-y-0.5 py-1 pl-3">
              {#each mailboxes as box}
                <div
                  role="group"
                  ondragover={(e) => { if (draggedMail && activeMailboxId !== box.id) { e.preventDefault(); dropTargetMailboxId = box.id; } }}
                  ondragleave={() => { if (dropTargetMailboxId === box.id) dropTargetMailboxId = null; }}
                  ondrop={(e) => handleDropOnMailbox(e, box)}
                  oncontextmenu={(e) => { e.preventDefault(); ctxMenu = { x: e.clientX, y: e.clientY, type: 'mailbox', mailbox: box }; }}
                  style="padding-left: {8 + (box.depth ?? 0) * 12}px"
                  class="group flex items-center justify-between gap-1 rounded-lg pr-1.5 text-xs transition-colors {dropTargetMailboxId === box.id ? 'ring-2 ring-[var(--env-accent)] env-active font-semibold' : ''} {activeMailboxId === box.id ? 'env-active env-accent-text font-semibold' : 'env-muted env-hover'}"
                >
                  <button
                    type="button"
                    onclick={() => { selectMailbox(box.id); mobileNavOpen = false; }}
                    class="flex min-w-0 flex-1 items-center gap-2 py-1.5 text-left"
                  >
                    <span class="shrink-0 opacity-80">{box.depth ? '📁' : (box.role && ROLE_META[box.role]?.icon) || '📁'}</span>
                    <span class="truncate">{folderDisplayName(box)}</span>
                    {#if box.role === 'drafts' && draftsCount > 0}
                      <span class="env-accent-soft ml-auto shrink-0 rounded-full px-1.5 py-0.5 text-[11px] font-semibold tabular-nums">{draftsCount}</span>
                    {/if}
                  </button>
                  <div class="flex shrink-0 items-center gap-1">
                    <button
                      type="button"
                      title="Marquer comme lu(s)"
                      aria-label="Marquer comme lu(s)"
                      disabled={batchBusy}
                      onclick={(e) => { e.stopPropagation(); handleMarkMailboxRead(box); }}
                      class="env-faint rounded px-1 py-0.5 text-[11px] opacity-0 hover:opacity-100 focus:opacity-100 group-hover:opacity-100"
                    >✓</button>
                    {#if box.role === 'trash' || box.role === 'junk'}
                      <button
                        type="button"
                        title={box.role === 'trash' ? 'Vider la corbeille' : 'Supprimer les indésirables'}
                        aria-label={box.role === 'trash' ? 'Vider la corbeille' : 'Supprimer les indésirables'}
                        onclick={(e) => { e.stopPropagation(); requestEmptyMailbox(box); }}
                        class="env-faint rounded px-1 py-0.5 text-[11px] opacity-0 hover:text-red-400 focus:opacity-100 group-hover:opacity-100"
                      >🗑️</button>
                    {:else if !box.role}
                      <button
                        type="button"
                        title="Supprimer le dossier"
                        aria-label="Supprimer le dossier"
                        onclick={(e) => { e.stopPropagation(); requestDeleteFolder(box); }}
                        class="env-faint rounded px-1 py-0.5 text-[11px] opacity-0 hover:text-red-400 focus:opacity-100 group-hover:opacity-100"
                      >🗑️</button>
                    {/if}
                    {#if box.unreadEmails > 0}
                      <span class="env-accent-soft rounded-full px-1.5 py-0.5 text-[11px] font-semibold">{box.unreadEmails}</span>
                    {/if}
                  </div>
                </div>
              {/each}
            </div>
          {/if}

          <button type="button" onclick={() => { activeTab = 'contacts'; mobileNavOpen = false; }} aria-current={activeTab === 'contacts' ? 'page' : undefined} title="Contacts" class="flex items-center gap-3 rounded-lg text-sm {navExpanded ? 'w-full px-3 py-2' : 'h-9 w-9 justify-center'} {activeTab === 'contacts' ? 'env-accent-text env-active font-semibold' : 'env-muted env-hover'}">
            <span>👤</span>{#if navExpanded}<span>Contacts</span>{/if}
          </button>
          <button type="button" onclick={() => { activeTab = 'calendar'; mobileNavOpen = false; }} aria-current={activeTab === 'calendar' ? 'page' : undefined} title="Calendrier" class="flex items-center gap-3 rounded-lg text-sm {navExpanded ? 'w-full px-3 py-2' : 'h-9 w-9 justify-center'} {activeTab === 'calendar' ? 'env-accent-text env-active font-semibold' : 'env-muted env-hover'}">
            <span>📅</span>{#if navExpanded}<span>Calendrier</span>{/if}
          </button>
          <button type="button" onclick={() => { activeTab = 'sieve'; mobileNavOpen = false; }} aria-current={activeTab === 'sieve' ? 'page' : undefined} title="Filtres (Sieve)" class="flex items-center gap-3 rounded-lg text-sm {navExpanded ? 'w-full px-3 py-2' : 'h-9 w-9 justify-center'} {activeTab === 'sieve' ? 'env-accent-text env-active font-semibold' : 'env-muted env-hover'}">
            <span>⚡</span>{#if navExpanded}<span>Filtres</span>{/if}
          </button>
          <button type="button" onclick={() => { activeTab = 'security'; mobileNavOpen = false; }} aria-current={activeTab === 'security' ? 'page' : undefined} title="Sécurité & Signatures" class="flex items-center gap-3 rounded-lg text-sm {navExpanded ? 'w-full px-3 py-2' : 'h-9 w-9 justify-center'} {activeTab === 'security' ? 'env-accent-text env-active font-semibold' : 'env-muted env-hover'}">
            <span>🛡️</span>{#if navExpanded}<span>Sécurité</span>{/if}
          </button>
        </nav>
      </div>

      <!-- Pied de barre latérale : stockage, thème, notifications, déconnexion -->
      <div class="env-border shrink-0 space-y-1 border-t p-2.5 {navExpanded ? '' : 'flex flex-col items-center'}">
        {#if quota && navExpanded}
          <div class="env-card mb-2 rounded-lg border p-2.5">
            <div class="env-muted mb-1 flex items-center justify-between text-[11px]">
              <span>Stockage</span>
              <span class="env-text font-semibold">{quota.percent} %</span>
            </div>
            <div class="env-subtle h-1.5 w-full overflow-hidden rounded-full">
              <div class="h-full rounded-full {quota.percent > 85 ? 'bg-red-500' : 'bg-[var(--env-accent)]'}" style="width: {quota.percent}%"></div>
            </div>
            <p class="env-faint mt-1 text-[11px]">{(quota.used / 1048576).toFixed(1)} Mo / {(quota.limit / 1073741824).toFixed(1)} Go</p>
          </div>
        {/if}

        <button type="button" onclick={cycleTheme} title={themeLabel} aria-label={themeLabel} class="env-muted env-hover flex items-center gap-3 rounded-lg text-sm {navExpanded ? 'w-full px-3 py-1.5' : 'h-9 w-9 justify-center'}">
          <span>{themeIcon}</span>{#if navExpanded}<span class="truncate">{themeLabel}</span>{/if}
        </button>
        <button type="button" onclick={handleEnablePush} title="Notifications" class="env-muted env-hover flex items-center gap-3 rounded-lg text-sm {navExpanded ? 'w-full px-3 py-1.5' : 'h-9 w-9 justify-center'}">
          <span>🔔</span>{#if navExpanded}<span>Notifications</span>{/if}
        </button>
        <button type="button" onclick={handleLogout} title="Déconnexion" class="env-muted flex items-center gap-3 rounded-lg text-sm hover:bg-red-500/10 hover:text-red-500 {navExpanded ? 'w-full px-3 py-1.5' : 'h-9 w-9 justify-center'}">
          <span>🚪</span>{#if navExpanded}<span>Déconnexion</span>{/if}
        </button>
      </div>
    </aside>

    <!-- Zone principale style AdGuard Home 1.0 (en-tête net + cartes blanches/sombres à bordures fines) -->
    <div class="flex min-w-0 flex-1 flex-col overflow-hidden">
      {#if activeTab !== 'mail'}
        <div class="env-panel env-border flex h-12 shrink-0 items-center gap-3 border-b px-3 md:hidden">
          <button
            type="button"
            onclick={() => (mobileNavOpen = !mobileNavOpen)}
            aria-label="Ouvrir le menu"
            class="env-muted env-hover rounded-lg p-1.5 text-base"
          >☰</button>
          <span class="env-text truncate text-base font-bold capitalize">{activeTab === 'sieve' ? 'Filtres' : activeTab === 'security' ? 'Sécurité' : activeTab === 'calendar' ? 'Calendrier' : 'Contacts'}</span>
        </div>
      {/if}

      {#if activeTab === 'mail'}
        <header class="env-panel env-border flex h-14 shrink-0 items-center justify-between gap-2 border-b px-3 md:gap-4 md:px-6">
          <div class="flex min-w-0 items-center gap-2 md:gap-3">
            <button
              type="button"
              onclick={() => {
                if (window.innerWidth < 768) {
                  mobileNavOpen = !mobileNavOpen;
                  if (mobileNavOpen) showFolders = true;
                } else if (!railExpanded) {
                  railExpanded = true; showFolders = true;
                } else {
                  showFolders = !showFolders;
                }
              }}
              title="Afficher/Masquer les dossiers"
              aria-label="Afficher/Masquer les dossiers"
              class="env-muted env-hover shrink-0 rounded-lg p-1.5 text-base"
            >☰</button>
            <h1 class="env-text truncate text-base font-bold tracking-tight md:text-xl">{folderDisplayName(activeMailbox)}</h1>
            {#if activeMailbox && activeMailbox.unreadEmails > 0}
              <span class="env-accent-soft hidden shrink-0 rounded-full px-2.5 py-0.5 text-xs font-semibold sm:inline-flex">{activeMailbox.unreadEmails} non lu(s)</span>
            {/if}
          </div>

          <div class="flex shrink-0 items-center gap-1.5 md:gap-2.5">
            {#if activeMailbox}
              <button
                type="button"
                disabled={batchBusy}
                onclick={() => handleMarkMailboxRead(activeMailbox!)}
                title="Tout marquer lu"
                aria-label="Tout marquer lu"
                class="env-input env-hover env-muted shrink-0 whitespace-nowrap rounded-lg border px-2.5 py-1.5 text-xs font-medium disabled:opacity-50 md:px-3"
              >
                ✓<span class="hidden sm:inline"> Tout marquer lu</span>
              </button>
            {/if}
            <button type="button" onclick={openNewComposer} class="env-accent-bg shrink-0 whitespace-nowrap rounded-lg px-3 py-1.5 text-xs font-semibold shadow-2xs hover:opacity-95 md:px-4">
              <span class="sm:hidden">+ Nouveau</span><span class="hidden sm:inline">Nouveau message (C)</span>
            </button>
          </div>
        </header>

        <div class="flex min-h-0 flex-1 gap-0 overflow-hidden p-2 md:gap-5 md:p-5">
          <!-- Carte liste des messages -->
          <section aria-label="Liste des messages" class="env-card w-full shrink-0 flex-col overflow-hidden rounded-xl border shadow-2xs md:w-[26rem] {selectedEmail ? 'hidden md:flex' : 'flex'}">
            <div class="env-border space-y-2 border-b p-3.5">
              <div class="relative flex items-center">
                <input
                  bind:this={searchInputEl} bind:value={searchQuery}
                  type="search"
                  aria-label="Rechercher dans les messages"
                  placeholder="Rechercher (expéditeur, objet, texte)..."
                  class="env-input w-full rounded-lg border py-1.5 pl-3 pr-8 text-xs"
                />
                {#if searchQuery}
                  <button
                    type="button"
                    onclick={() => (searchQuery = '')}
                    aria-label="Effacer la recherche"
                    class="env-faint hover:env-text absolute right-2.5 text-xs"
                  >✕</button>
                {/if}
              </div>

              <div class="flex flex-wrap items-center gap-1.5 text-xs">
                <button
                  type="button"
                  onclick={() => (filterUnreadOnly = !filterUnreadOnly)}
                  class="rounded-md border px-2.5 py-1 font-medium {filterUnreadOnly ? 'env-accent-soft border-[var(--env-accent)]/50 font-semibold' : 'env-input env-muted'}"
                >Non lus</button>
                <button
                  type="button"
                  onclick={() => (filterAttachmentsOnly = !filterAttachmentsOnly)}
                  class="rounded-md border px-2.5 py-1 font-medium {filterAttachmentsOnly ? 'env-accent-soft border-[var(--env-accent)]/50 font-semibold' : 'env-input env-muted'}"
                >📎 PJ</button>
                <button
                  type="button"
                  onclick={() => (groupThreads = !groupThreads)}
                  class="rounded-md border px-2.5 py-1 font-medium {groupThreads ? 'env-accent-soft border-[var(--env-accent)]/50 font-semibold' : 'env-input env-muted'}"
                >Fils</button>
                <button
                  type="button"
                  onclick={toggleSelectAll}
                  class="ml-auto rounded-md border px-2.5 py-1 font-medium {selectedIds.length > 0 ? 'env-accent-soft border-[var(--env-accent)]/50 font-semibold' : 'env-input env-muted'}"
                >{selectedIds.length > 0 ? `${selectedIds.length} sél.` : 'Sélection'}</button>
              </div>

              {#if selectedIds.length > 0}
                <div class="env-subtle env-border mt-2 flex flex-wrap items-center gap-1.5 rounded-lg border p-2 text-xs">
                  <button type="button" disabled={batchBusy} onclick={handleBulkRead} class="env-input env-hover rounded-md border px-2 py-1 font-medium">✓ Lu</button>
                  <button type="button" disabled={batchBusy} onclick={handleBulkArchive} class="env-input env-hover rounded-md border px-2 py-1 font-medium">Archiver</button>
                  <select
                    aria-label="Déplacer la sélection vers"
                    bind:value={bulkMoveTarget}
                    onchange={handleBulkMove}
                    disabled={batchBusy}
                    class="env-input max-w-32 rounded-md border px-2 py-1 text-xs"
                  >
                    <option value="">Déplacer…</option>
                    {#each mailboxes as box}
                      <option value={box.id}>{box.name}</option>
                    {/each}
                  </select>
                  <button type="button" disabled={batchBusy} onclick={handleBulkDelete} class="rounded-md border border-red-500/40 px-2 py-1 font-medium text-red-400 hover:bg-red-500/10">Supprimer</button>
                  <button type="button" onclick={() => (selectedIds = [])} aria-label="Annuler la sélection" class="env-faint hover:env-text ml-auto px-1">✕</button>
                </div>
              {/if}
            </div>

            <div class="env-divider flex-1 divide-y overflow-y-auto">
              {#each displayedEntries as entry}
                {@const mail = entry.lead}
                {@const isRowUnread = entry.unreadCount > 0 || mail.isUnread}
                {@const _isDraft = Boolean(mail.keywords?.['$draft']) || mailboxes.find((m) => m.id === activeMailboxId)?.role === 'drafts'}
                {#if _isDraft}
                  <button type="button" onclick={(e) => { e.stopPropagation(); resumeDraft(mail); }} class="env-accent-soft env-accent-text rounded-lg border border-[#48B17F]/35 px-2 py-0.5 text-[11px] font-semibold">Reprendre le brouillon</button>
                {/if}
                <button
                  type="button"
                  draggable={true}
                  ondragstart={(e) => handleMailDragStart(e, mail)}
                  ondragend={handleMailDragEnd}
                  onclick={() => openEmail(mail)}
                  oncontextmenu={(e) => { e.preventDefault(); ctxMenu = { x: e.clientX, y: e.clientY, type: 'mail', mail }; }}
                  class="env-hover flex w-full items-center gap-3 px-4 py-3 text-left transition-colors {selectedEmail?.id === mail.id ? 'env-active' : ''} {draggedMail?.id === mail.id ? 'opacity-60' : ''}"
                >
                  <input
                    type="checkbox"
                    aria-label="Sélectionner {mail.subject || 'ce message'}"
                    checked={selectedIds.includes(mail.id)}
                    onclick={(e) => e.stopPropagation()}
                    onchange={() => toggleSelectMail(mail.id)}
                    class="h-4 w-4 shrink-0 cursor-pointer accent-[var(--env-accent)]"
                  />
                  <SenderAvatar name={mail.from[0]?.name} email={mail.from[0]?.email} />
                  <div class="min-w-0 flex-1">
                    <div class="flex items-center justify-between gap-2">
                      <span class="truncate text-sm {isRowUnread ? 'env-text font-bold' : 'env-muted font-medium'}">{mail.from[0]?.name || mail.from[0]?.email || 'Inconnu'}</span>
                      <div class="flex shrink-0 items-center gap-1.5">
                        {#if entry.hasAttachment}
                          <span class="env-faint text-xs" title="Pièce jointe">📎</span>
                        {/if}
                        {#if entry.threadItems.length > 1}
                          <span class="env-accent-soft rounded-full px-1.5 py-0.5 text-[11px] font-semibold">{entry.threadItems.length}</span>
                        {/if}
                        <span class="env-faint text-xs tabular-nums">{new Date(mail.receivedAt).toLocaleDateString('fr-FR', { day: '2-digit', month: 'short' })}</span>
                      </div>
                    </div>
                    <p class="truncate text-sm {isRowUnread ? 'env-text font-medium' : 'env-muted'}">{mail.subject || '(Sans objet)'}</p>
                    <p class="env-faint truncate text-xs">{mail.preview}</p>
                  </div>
                </button>
              {:else}
                <div class="env-faint p-10 text-center text-sm">
                  {searchQuery || filterUnreadOnly || filterAttachmentsOnly ? 'Aucun message ne correspond aux filtres.' : 'Aucun message dans ce dossier.'}
                </div>
              {/each}
            </div>
          </section>

          <!-- Carte lecteur de message -->
          <main class="min-w-0 flex-1 flex-col {selectedEmail ? 'flex' : 'hidden md:flex'}">
            {#if selectedEmail && activeBody && activeAccountId}
              <div class="env-panel env-border mb-2 flex shrink-0 items-center justify-between rounded-xl border px-3 py-2 md:hidden">
                <button
                  type="button"
                  onclick={() => { selectedEmail = null; activeBody = null; }}
                  class="env-accent-text flex items-center gap-1.5 text-xs font-semibold"
                >
                  ← Retour aux messages
                </button>
              </div>
              <div class="min-h-0 flex-1">
              <MailReader
                accountId={activeAccountId}
                jmapAccountId={activeBody.jmapAccountId}
                subject={selectedEmail.subject}
                from={selectedEmail.from.map((f) => f.name ? f.name + ' <' + f.email + '>' : f.email).join(', ')}
                receivedAt={selectedEmail.receivedAt}
                html={activeBody.html}
                text={activeBody.text}
                attachments={activeBody.attachments}
                threadMessages={activeThreadMessages}
                selectedMessageId={selectedEmail.id}
                onSelectThreadMessage={async (msgId) => {
                  const found = emails.find((x) => x.id === msgId);
                  if (found) await openEmail(found);
                }}
                onArchive={() => handleArchive(selectedEmail!)}
                onReply={() => startReply(false)}
                onReplyAll={() => startReply(true)}
                onForward={startForward}
              />
              </div>
            {:else}
              <div class="env-card env-faint flex h-full items-center justify-center rounded-xl border text-sm shadow-2xs">Sélectionne un message</div>
            {/if}
          </main>
        </div>
      {:else if activeTab === 'contacts' && activeAccountId}
        <main class="min-w-0 flex-1 overflow-hidden p-2 md:p-5"><div class="env-card h-full overflow-hidden rounded-xl border shadow-2xs"><ContactsView accountId={activeAccountId} onComposeTo={openNewComposerTo} /></div></main>
      {:else if activeTab === 'calendar' && activeAccountId}
        <main class="min-w-0 flex-1 overflow-hidden p-2 md:p-5"><div class="env-card h-full overflow-hidden rounded-xl border shadow-2xs"><CalendarView accountId={activeAccountId} organizerEmail={activeAccount?.username || ''} /></div></main>
      {:else if activeTab === 'sieve' && activeAccountId}
        <main class="min-w-0 flex-1 overflow-hidden p-2 md:p-5"><div class="env-card h-full overflow-hidden rounded-xl border shadow-2xs"><SieveView accountId={activeAccountId} {mailboxes} prefill={sievePrefill} onPrefillConsumed={() => (sievePrefill = null)} /></div></main>
      {:else if activeTab === 'security' && activeAccount}
        <main class="min-w-0 flex-1 overflow-hidden p-2 md:p-5"><div class="env-card h-full overflow-hidden rounded-xl border shadow-2xs"><SecurityView account={activeAccount} onLogout={handleLogout} /></div></main>
      {/if}
    </div>
  </div>
{/if}

{#if showAccountModal}
  <AccountModal onAdded={loadAccounts} onClose={() => (showAccountModal = false)} />
{/if}

{#if showComposer}
  <div
    role="dialog"
    aria-modal="true"
    aria-labelledby="composer-title"
    tabindex="-1"
    onclick={() => !uploading && closeComposer()}
    onkeydown={(e) => e.key === 'Escape' && !uploading && closeComposer()}
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/65 p-4 backdrop-blur-sm"
  >
    <div role="presentation" onclick={(e) => e.stopPropagation()} class="w-full max-w-lg">
      <form onsubmit={handleSend} class="env-card space-y-3.5 rounded-xl border p-7 shadow-2xl">
        <div class="flex items-center justify-between gap-2">
          <h3 id="composer-title" class="env-text text-lg font-semibold">Nouveau message</h3>
          {#if draftStatus}
            <span class="env-faint text-xs">{draftStatus}</span>
          {/if}
        </div>
        <input list="compose-to-suggestions" bind:value={composeTo} type="text" aria-label="Destinataire" placeholder="Destinataire(s)" required class="env-input w-full rounded-xl border px-3.5 py-2.5 text-sm" />
        <input bind:value={composeSubject} aria-label="Objet" placeholder="Objet" required class="env-input w-full rounded-xl border px-3.5 py-2.5 text-sm" />
        <textarea bind:value={composeText} onpaste={handleComposePaste} rows="9" aria-label="Message" placeholder="Message... (collez une image pour l'insérer inline)" required class="env-input w-full rounded-lg border p-3.5 text-sm"></textarea>
        <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
          <div class="flex items-center gap-2">
            <label class="env-input env-hover env-muted cursor-pointer rounded-xl border px-3 py-2 text-xs font-medium">
              {uploading ? 'Upload...' : '📎 Fichier'}
              <input type="file" multiple onchange={handleFileUpload} class="hidden" aria-label="Joindre des fichiers" />
            </label>
            <label class="env-input env-hover env-muted cursor-pointer rounded-xl border px-3 py-2 text-xs font-medium">
              🖼️ Image
              <input type="file" accept="image/*" multiple onchange={handleInlineImageUpload} class="hidden" aria-label="Insérer une image inline" />
            </label>
          </div>
          <div class="flex gap-2">
            {#if composeDraftId}
              <button type="button" disabled={uploading} onclick={handleDeleteDraft} class="rounded-xl border border-red-500/40 px-3 py-2 text-xs font-medium text-red-400 hover:bg-red-500/10">Supprimer le brouillon</button>
            {/if}
            <button type="button" onclick={closeComposer} class="env-muted env-hover rounded-xl px-4 py-2 text-sm">Annuler</button>
            <button disabled={uploading} class="env-accent-bg rounded-xl px-5 py-2 text-sm font-semibold hover:opacity-95 disabled:opacity-50">Envoyer</button>
          </div>
        </div>
        {#if composeFiles.length}
          <div class="flex flex-wrap gap-1.5 pt-1">
            {#each composeFiles as f, idx}
              <span class="env-subtle env-muted inline-flex items-center gap-1.5 rounded-xl border px-2.5 py-1 text-xs">
                <span>{f.disposition === 'inline' ? '🖼️' : '📎'} {f.name}</span>
                <button
                  type="button"
                  onclick={() => removeComposeFile(idx)}
                  aria-label="Retirer {f.name}"
                  class="hover:opacity-75"
                >
                  ✕
                </button>
              </span>
            {/each}
          </div>
        {/if}
      </form>
    </div>
  </div>
{/if}

{#if ctxMenu}
  <ContextMenu
    x={ctxMenu.x}
    y={ctxMenu.y}
    type={ctxMenu.type}
    mail={ctxMenu.mail}
    mailbox={ctxMenu.mailbox}
    {mailboxes}
    onClose={() => (ctxMenu = null)}
    onAction={handleContextAction}
  />
{/if}

{#if confirmDialog}
  <ConfirmModal
    title={confirmDialog.title}
    message={confirmDialog.message}
    confirmLabel={confirmDialog.confirmLabel}
    onConfirm={confirmDialog.onConfirm}
    onCancel={() => (confirmDialog = null)}
  />
{/if}

{#if showShortcutsModal}
  <div
    role="dialog"
    aria-modal="true"
    aria-labelledby="shortcuts-title"
    tabindex="-1"
    onclick={() => (showShortcutsModal = false)}
    onkeydown={(e) => e.key === 'Escape' && (showShortcutsModal = false)}
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/65 p-4 backdrop-blur-sm"
  >
    <div role="presentation" onclick={(e) => e.stopPropagation()} class="env-card w-full max-w-md space-y-4 rounded-xl border p-6 shadow-2xl">
      <div class="flex items-center justify-between">
        <h3 id="shortcuts-title" class="env-text text-base font-semibold">Raccourcis clavier</h3>
        <button type="button" onclick={() => (showShortcutsModal = false)} aria-label="Fermer" class="env-muted env-hover rounded-xl px-2 py-1 text-sm">✕</button>
      </div>
      <dl class="divide-y env-divider text-xs">
        <div class="flex items-center justify-between py-2"><dt class="env-muted">Message suivant / précédent</dt><dd class="font-mono"><kbd>j</kbd> / <kbd>k</kbd></dd></div>
        <div class="flex items-center justify-between py-2"><dt class="env-muted">Répondre</dt><dd class="font-mono"><kbd>r</kbd></dd></div>
        <div class="flex items-center justify-between py-2"><dt class="env-muted">Archiver</dt><dd class="font-mono"><kbd>e</kbd></dd></div>
        <div class="flex items-center justify-between py-2"><dt class="env-muted">Rechercher</dt><dd class="font-mono"><kbd>/</kbd></dd></div>
        <div class="flex items-center justify-between py-2"><dt class="env-muted">Afficher cette aide</dt><dd class="font-mono"><kbd>?</kbd></dd></div>
      </dl>
    </div>
  </div>
{/if}
<datalist id="compose-to-suggestions">
  {#each composeSuggestions as addr}
    <option value={addr}></option>
  {/each}
</datalist>

{#if selectedIds.length > 0}
  <div
    data-testid="floating-bulk-bar"
    class="env-card fixed bottom-4 left-1/2 z-40 flex -translate-x-1/2 items-center gap-2 rounded-2xl border px-4 py-2.5 shadow-2xl backdrop-blur-md"
  >
    <span class="env-text text-xs font-semibold">{selectedIds.length} sélectionné(s)</span>
    <button
      type="button"
      onclick={() => void handleBulkArchive()}
      class="env-accent-bg rounded-xl px-3 py-1.5 text-xs font-semibold"
    >
      Archiver
    </button>
    <button
      type="button"
      onclick={() => (selectedIds = [])}
      class="env-input env-muted rounded-xl border px-2.5 py-1.5 text-xs"
    >
      ✕
    </button>
  </div>
{/if}
{#if isOffline || outboxCount > 0}
  <div class="env-subtle env-border fixed bottom-4 right-4 z-40 flex items-center gap-2 rounded-xl border px-3 py-1.5 text-xs shadow-lg">
    <span>{isOffline ? '📡 Hors-ligne' : '📤 En attente'}</span>
    {#if outboxCount > 0}
      <span class="font-semibold">({outboxCount} Outbox)</span>
    {/if}
  </div>
{/if}
