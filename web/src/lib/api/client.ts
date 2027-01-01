import type { components } from './schema.d.ts';

type Schemas = components['schemas'];
export type TreeNode = Schemas['NodeBody'];
export type Entry = Schemas['EntryBody'];
export type EntryType = Schemas['Type'];
export type Field = Schemas['Field'];
export type Interface = Schemas['Interface'];
export type Port = Schemas['Port'];
export type User = Schemas['UserBody'];
export type EntryInput = Omit<Schemas['UpdateEntryInputBody'], 'revision' | '$schema'>;
export type TypeInput = Schemas['TypeBody'];
export type Revision = Schemas['RevisionBody'];
export type Draft = Schemas['DraftBody'];
export type LibraryItem = Schemas['Text'];
export type LibraryInput = Schemas['LibraryBody'];
export type FileInfo = Schemas['File'];
export type FileVersion = Schemas['Version'];
export type FileDetail = Omit<Schemas['FileDetailOutputBody'], '$schema'>;
export type FileFolder = Schemas['Folder'];
export type FilePreview = Schemas['Preview'];
export type FileInput = Omit<Schemas['FileUpdateInputBody'], '$schema'>;
export type Uploaded = Omit<Schemas['UploadOutputBody'], '$schema'>;
export type FileQuery = Partial<Record<'folder' | 'entry' | 'category' | 'tag' | 'name', string>> & { all?: boolean; limit?: number; offset?: number };
export type Hit = Schemas['Hit'];
export type SearchQuery = Partial<Record<'q' | 'kind' | 'type' | 'status' | 'tag' | 'folder', string>> & { limit?: number; offset?: number };
export type Tree = Schemas['TreeOutputBody'];
export type GraphNode = Schemas['GraphNode'];
export type Relation = Schemas['RelationBody'];
export type RelationType = Relation['type'];
export type GraphData = Omit<Schemas['GraphOutputBody'], '$schema'>;
export type ImpactStep = Schemas['ImpactStep'];
export type Impact = Omit<Schemas['ImpactOutputBody'], '$schema'>;
export type End = Schemas['End'];
export type Cable = Schemas['Cable'];
export type CableInput = Omit<Schemas['Spec'], '$schema'>;
export type EntryCable = Schemas['EntryCable'];
export type Device = Schemas['DeviceBody'];
export type Station = Schemas['StationBody'];
export type TopologyLink = Schemas['TopologyLink'];
export type Topology = Schemas['TopologyBody'];
export type NetPath = Omit<Schemas['PathOutputBody'], '$schema'>;
export type BootOrder = Schemas['BootBody'];
export type Handbook = Omit<Schemas['HandbookOutputBody'], '$schema'>;
export type HandbookEntry = Schemas['HandbookEntry'];
export type Reservation = Schemas['Reservation'];
export type EntryRef = Schemas['EntryRef'];
export type ListedEntry = Schemas['ListedEntry'];
export type Change = Schemas['Change'];
export type Address = Schemas['Address'];
export type Network = Schemas['Network'];
export type Networks = Omit<Schemas['Networks'], '$schema'>;
export type Rack = Schemas['Rack'];
export type Slot = Schemas['Slot'];
export type Placement = Pick<Slot, 'unit' | 'height' | 'face'>;
export type ViewFilter = Schemas['Filter'];
export type ViewConfig = Schemas['Config'];
export type Display = ViewConfig['display'];
export type SavedView = Schemas['View'];
export type ViewInput = Omit<Schemas['ViewBody'], '$schema'>;
export type Account = Schemas['AccountBody'];
export type Role = Schemas['RoleBody'];
export type Rule = Schemas['RuleBody'];
export type Token = Schemas['TokenBody'];
export type Providers = Omit<Schemas['ProvidersOutputBody'], '$schema'>;
export type Provider = 'oidc' | 'saml' | 'ldap';
export type LoginResult = { user?: User; challenge?: string };
export type Comment = Schemas['CommentBody'];
export type Marks = Pick<Schemas['MarksBody'], 'favorite' | 'watching' | 'inherited'>;
export type Shelf = Omit<Schemas['ShelfOutputBody'], '$schema'>;
export type Notification = Schemas['NotificationBody'];
export type Trash = Omit<Schemas['TrashOutputBody'], '$schema'>;
export type AuditEntry = Schemas['AuditBody'];
export type Webhook = Schemas['WebhookBody'];
export type WebhookInput = Schemas['WebhookInputBody'];
export type Source = Schemas['SourceBody'];
export type SourceInput = Schemas['SourceInputBody'];
export type SourceTrial = Omit<Schemas['TrySourceOutputBody'], '$schema'>;
export type Proposal = Schemas['ProposalBody'];
export type Finds = Omit<Schemas['InboxOutputBody'], '$schema'>;
export type FindIssue = Schemas['IssueBody'];
export type FindSummary = Omit<Schemas['DiscoverySummaryOutputBody'], '$schema'>;
export type EntryFinds = Omit<Schemas['EntryDiscoveryOutputBody'], '$schema'>;
export type AcceptChoice = NonNullable<Schemas['AcceptInputBody']['items']>[number];
export type AcceptResult = Schemas['AcceptResult'];
export type FirstSteps = Omit<Schemas['GettingStartedOutputBody'], '$schema'>;
export type About = Omit<Schemas['AboutOutputBody'], '$schema'>;
export type Updates = Omit<Schemas['UpdatesBody'], '$schema'>;
export type Backups = Omit<Schemas['BackupsOutputBody'], '$schema'>;
export type Delivery = Schemas['DeliveryBody'];
export type ShareLink = Schemas['ShareLinkBody'];
export type SharedPage = Omit<Schemas['SharedPageOutputBody'], '$schema'>;
export type ImportSummary = Schemas['Summary'];
export type ImportJob = Schemas['Job'];
export type Finding = Schemas['Finding'];
export type Check = Schemas['CheckBody'];
export type CheckConfig = Schemas['CheckConfig'];
export type CheckHistory = Schemas['HistoryOutputBody'];
export type Conflicts = Omit<Schemas['Conflicts'], '$schema'>;
export type Overdue = Schemas['OverdueBody'];
export type Hinted = Schemas['HintedBody'];
export type Compose = Omit<Schemas['Compose'], '$schema'>;
export type BookStack = { url: string; tokenId: string; tokenSecret: string };
export type EntryQuery = Partial<ViewFilter> & { sort?: string; desc?: boolean; limit?: number; offset?: number };

/** code ist stabil und wird in messages.ts übersetzt; fields ordnet Fehler den Eingaben zu. */
export class ApiError extends Error {
	readonly status: number;
	readonly code: string;
	readonly fields: Record<string, string>;
	constructor(status: number, code: string, fields: Record<string, string> = {}) {
		super(code);
		this.status = status;
		this.code = code;
		this.fields = fields;
	}
}

let onUnauthorized: () => void = () => {};
export function setUnauthorizedHandler(fn: () => void) {
	onUnauthorized = fn;
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
	let res: Response;
	try {
		res = await fetch(`/api/v1${path}`, {
			method,
			headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
			body: body === undefined ? undefined : JSON.stringify(body)
		});
	} catch {
		throw new ApiError(0, 'network');
	}
	if (res.ok) return (res.status === 204 || res.status === 202 ? undefined : await res.json()) as T;

	throw failure(res.status, await res.text().catch(() => ''));
}

function failure(status: number, body: string): ApiError {
	// Vorgeschaltete Proxys antworten bei Störungen oft mit HTML statt JSON.
	let problem: Schemas['ErrorModel'] | null = null;
	try {
		problem = JSON.parse(body) as Schemas['ErrorModel'];
	} catch {
		if (status === 413) return new ApiError(status, 'too_large');
	}
	const fields: Record<string, string> = {};
	for (const e of problem?.errors ?? []) {
		if (e.location) fields[e.location.replace(/^body\./, '')] ??= e.message ?? '';
	}
	const code = status === 422 && problem?.errors?.length ? 'validation' : (problem?.detail ?? 'internal');
	if (code === 'login_required') onUnauthorized();
	return new ApiError(status, code, fields);
}

/** fetch meldet beim Senden keinen Fortschritt, daher XMLHttpRequest. */
function upload<T = Uploaded>(path: string, file: Blob, onprogress: (share: number) => void): Promise<T> {
	return new Promise((resolve, reject) => {
		const xhr = new XMLHttpRequest();
		xhr.open('POST', `/api/v1${path}`);
		xhr.setRequestHeader('Content-Type', 'application/octet-stream');
		xhr.upload.onprogress = (e) => e.lengthComputable && onprogress(e.loaded / e.total);
		xhr.onerror = () => reject(new ApiError(0, 'network'));
		xhr.onload = () => (xhr.status < 300 ? resolve(JSON.parse(xhr.responseText) as T) : reject(failure(xhr.status, xhr.responseText)));
		xhr.send(file);
	});
}

function params(query: Record<string, string | number | boolean | undefined>): string {
	const p = new URLSearchParams();
	for (const [key, value] of Object.entries(query)) if (value) p.set(key, String(value));
	return p.size ? `?${p}` : '';
}

const id = encodeURIComponent;

export const api = {
	setupNeeded: () => call<{ needed: boolean }>('GET', '/setup').then((r) => r.needed),
	setup: (b: { token: string; username: string; displayName: string; password: string }) => call<LoginResult>('POST', '/setup', b),
	login: (username: string, password: string) => call<LoginResult>('POST', '/auth/login', { username, password }),
	completeLogin: (challenge: string, code: string) => call<LoginResult>('POST', '/auth/totp', { challenge, code }),
	providers: () => call<Providers>('GET', '/auth/providers'),
	startLogin: (provider: Provider, next: string) => call<{ url: string }>('POST', `/auth/${provider}/start`, { next }).then((r) => r.url),
	logout: () => call<void>('POST', '/auth/logout'),
	me: () => call<User>('GET', '/me'),
	changePassword: (current: string, next: string, revokeTokens: boolean) => call<void>('POST', '/me/password', { current, next, revokeTokens }),
	identities: () => call<{ providers: string[] }>('GET', '/me/identities').then((r) => r.providers),
	linkIdentity: (provider: Provider) => call<{ url: string }>('POST', `/me/identities/${provider}/start`, {}).then((r) => r.url),
	linkLDAP: (username: string, password: string) => call<void>('POST', '/me/identities/ldap', { username, password }),
	unlinkIdentity: (provider: string) => call<void>('DELETE', `/me/identities/${id(provider)}`),
	mfa: () => call<{ enabled: boolean; recovery: number }>('GET', '/me/totp'),
	beginMFA: (password: string) => call<{ secret: string; url: string; qr: string }>('POST', '/me/totp', { password }),
	confirmMFA: (code: string) => call<{ codes: string[] }>('POST', '/me/totp/confirm', { code }).then((r) => r.codes),
	disableMFA: (password: string) => call<void>('POST', '/me/totp/disable', { password }),
	tokens: () => call<{ tokens: Token[] }>('GET', '/tokens').then((r) => r.tokens),
	createToken: (t: { name: string; readOnly: boolean; expiresAt?: string }) => call<Token>('POST', '/tokens', t),
	removeToken: (token: string) => call<void>('DELETE', `/tokens/${id(token)}`),
	shelf: () => call<Shelf>('GET', '/me/shelf'),
	notifications: () => call<{ unread: number; notifications: Notification[] }>('GET', '/me/notifications'),
	unread: () => call<{ unread: number }>('GET', '/me/notifications/unread').then((r) => r.unread),
	readNotifications: (notification = '') => call<void>('POST', '/me/notifications/read', { id: notification }),

	users: () => call<{ users: Account[] }>('GET', '/users').then((r) => r.users),
	createUser: (u: { username: string; displayName: string; password: string; roles: string[] }) => call<Account>('POST', '/users', u),
	updateUser: (user: string, u: { displayName: string; disabled: boolean; roles: string[] }) => call<Account>('PUT', `/users/${id(user)}`, u),
	resetPassword: (user: string, password: string) => call<void>('POST', `/users/${id(user)}/password`, { password }),
	resetMFA: (user: string) => call<void>('DELETE', `/users/${id(user)}/totp`),
	removeUser: (user: string) => call<void>('DELETE', `/users/${id(user)}`),
	roles: () => call<{ roles: Role[] }>('GET', '/roles').then((r) => r.roles),
	saveRole: (role: string, name: string) => (role ? call<Role>('PUT', `/roles/${id(role)}`, { name }) : call<Role>('POST', '/roles', { name })),
	removeRole: (role: string) => call<void>('DELETE', `/roles/${id(role)}`),
	rules: (node: string) => call<{ rules: Rule[]; inherited: Rule[] }>('GET', node ? `/nodes/${id(node)}/acl` : '/acl'),
	setRules: (node: string, rules: Rule[]) => call<void>('PUT', node ? `/nodes/${id(node)}/acl` : '/acl', { rules }),
	audit: (query: { group?: string; user?: string; before?: string }) => call<{ entries: AuditEntry[]; more: boolean }>('GET', `/audit${params(query)}`),
	webhooks: () => call<{ webhooks: Webhook[]; events: string[] }>('GET', '/webhooks'),
	saveWebhook: (hook: string, w: WebhookInput) => (hook ? call<Webhook>('PUT', `/webhooks/${id(hook)}`, w) : call<Webhook>('POST', '/webhooks', w)),
	removeWebhook: (hook: string) => call<void>('DELETE', `/webhooks/${id(hook)}`),
	pingWebhook: (hook: string) => call<Delivery>('POST', `/webhooks/${id(hook)}/ping`),
	sources: () => call<{ sources: Source[] }>('GET', '/sources').then((r) => r.sources),
	saveSource: (source: string, s: SourceInput) => (source ? call<Source>('PUT', `/sources/${id(source)}`, s) : call<Source>('POST', '/sources', s)),
	removeSource: (source: string) => call<void>('DELETE', `/sources/${id(source)}`),
	trySource: (s: SourceInput & { id?: string }) => call<SourceTrial>('POST', '/sources/try', s),
	scanSource: (source: string) => call<void>('POST', `/sources/${id(source)}/scan`),
	finds: () => call<Finds>('GET', '/discoveries'),
	findSummary: () => call<FindSummary>('GET', '/discoveries/summary'),
	acceptFinds: (items: AcceptChoice[]) => call<{ results: AcceptResult[] }>('POST', '/discoveries/accept', { items }).then((r) => r.results),
	ignoreFinds: (keys: string[], ignored: boolean) => call<void>('POST', '/discoveries/ignore', { keys, ignored }),
	entryFinds: (entry: string) => call<EntryFinds>('GET', `/entries/${id(entry)}/discovery`),
	adoptFind: (entry: string, key: string) => call<void>('POST', `/entries/${id(entry)}/discovery/adopt`, { key }),
	releaseFinds: (entry: string) => call<void>('DELETE', `/entries/${id(entry)}/discovery`),
	firstSteps: () => call<FirstSteps>('GET', '/getting-started'),
	showFirstSteps: (shown: boolean) => call<void>('PUT', '/getting-started', { shown }),
	about: () => call<About>('GET', '/about'),
	checkUpdates: () => call<Updates>('POST', '/updates/check'),
	setUpdates: (auto: boolean) => call<Updates>('PUT', '/updates', { auto }),
	backups: () => call<Backups>('GET', '/backups'),
	startBackup: () => call<void>('POST', '/backups'),
	deliveries: (hook: string) => call<{ deliveries: Delivery[] }>('GET', `/webhooks/${id(hook)}/deliveries`).then((r) => r.deliveries),

	comments: (node: string) => call<{ comments: Comment[] }>('GET', `/entries/${id(node)}/comments`).then((r) => r.comments),
	saveComment: (node: string, comment: string, body: string) =>
		comment ? call<Comment>('PUT', `/comments/${id(comment)}`, { body }) : call<Comment>('POST', `/entries/${id(node)}/comments`, { body }),
	removeComment: (comment: string) => call<void>('DELETE', `/comments/${id(comment)}`),
	marks: (node: string) => call<Marks>('GET', `/nodes/${id(node)}/marks`),
	setMarks: (node: string, favorite: boolean, watching: boolean) => call<void>('PUT', `/nodes/${id(node)}/marks`, { favorite, watching }),
	visit: (node: string) => call<void>('POST', `/entries/${id(node)}/visit`),
	shareLinks: (node: string) => call<{ links: ShareLink[] }>('GET', `/entries/${id(node)}/share-links`).then((r) => r.links),
	createShareLink: (node: string, expiresAt: string) => call<ShareLink>('POST', `/entries/${id(node)}/share-links`, { expiresAt }),
	removeShareLink: (link: string) => call<void>('DELETE', `/share-links/${id(link)}`),
	sharedPage: (token: string) => call<SharedPage>('GET', `/share/${id(token)}`),

	trash: () => call<Trash>('GET', '/trash'),
	undelete: (kind: 'nodes' | 'files', item: string) => call<void>('POST', `/trash/${kind}/${id(item)}/restore`),
	purge: (kind: 'nodes' | 'files', item: string) => call<void>('DELETE', `/trash/${kind}/${id(item)}`),

	features: () => call<{ pdf: boolean; passwordManager: string }>('GET', '/features'),
	importMarkdown: (zip: Blob, to: { parent: string; title: string; dryRun: boolean }, onprogress: (share: number) => void) =>
		upload<{ summary?: ImportSummary; job?: ImportJob }>(`/import/markdown${params(to)}`, zip, onprogress),
	previewBookStack: (b: BookStack) => call<ImportSummary>('POST', '/import/bookstack/preview', b),
	importBookStack: (b: BookStack & { parentId: string; title: string }) => call<ImportJob>('POST', '/import/bookstack', b),
	composePreview: (c: Compose) => call<{ summary: ImportSummary }>('POST', '/import/compose?dryRun=true', c).then((r) => r.summary),
	importCompose: (c: Compose) => call<{ job: ImportJob }>('POST', '/import/compose', c).then((r) => r.job),
	importJob: () => call<ImportJob>('GET', '/import/job'),
	cancelImport: () => call<void>('DELETE', '/import/job'),

	tree: () => call<Tree>('GET', '/tree'),
	createFolder: (parentId: string, title: string) => call<TreeNode>('POST', '/folders', { parentId, title }),
	rename: (node: string, title: string) => call<TreeNode>('PATCH', `/nodes/${id(node)}`, { title }),
	move: (node: string, parentId: string, beforeId = '') => call<void>('POST', `/nodes/${id(node)}/move`, { parentId, beforeId }),
	remove: (node: string) => call<void>('DELETE', `/nodes/${id(node)}`),

	entry: (node: string) => call<Entry>('GET', `/entries/${id(node)}`),
	createEntry: (parentId: string, typeId: string, e: EntryInput) => call<Entry>('POST', '/entries', { parentId, typeId, ...e }),
	updateEntry: (node: string, revision: number, e: EntryInput) => call<Entry>('PUT', `/entries/${id(node)}`, { revision, ...e }),

	markReviewed: (node: string) => call<void>('POST', `/entries/${id(node)}/review`),
	setReviewDays: (node: string, days?: number) => call<void>('PUT', `/entries/${id(node)}/review`, { days }),
	overdue: (limit: number) => call<{ entries: Overdue[] }>('GET', `/overdue${params({ limit })}`).then((r) => r.entries),
	secretHints: () => call<{ entries: Hinted[] }>('GET', '/secret-hints').then((r) => r.entries),
	dismissSecret: (node: string, fingerprint: string) => call<void>('DELETE', `/entries/${id(node)}/secret-hints/${id(fingerprint)}`),
	conflicts: (entry = '', dismissed = false) => call<Conflicts>('GET', `/conflicts${params({ entry, dismissed: dismissed ? 'true' : '' })}`),
	dismissConflict: (key: string) => call<void>('PUT', `/conflicts/${id(key)}/dismissal`),
	restoreConflict: (key: string) => call<void>('DELETE', `/conflicts/${id(key)}/dismissal`),
	checks: () => call<{ checks: Check[] }>('GET', '/checks').then((r) => r.checks),
	checkHistory: (node: string) => call<CheckHistory>('GET', `/entries/${id(node)}/check/history`),
	tryCheck: (c: CheckConfig) => call<{ error: string; latencyMs: number }>('POST', '/checks/try', c),
	saveCheck: (node: string, c: CheckConfig) => call<void>('PUT', `/entries/${id(node)}/check`, c),
	removeCheck: (node: string) => call<void>('DELETE', `/entries/${id(node)}/check`),

	draft: (node: string) => call<{ draft?: Draft; editors: string[] }>('GET', `/entries/${id(node)}/draft`),
	saveDraft: (node: string, revision: number, content: EntryInput) =>
		call<{ editors: string[]; secrets: Finding[] }>('PUT', `/entries/${id(node)}/draft`, { revision, content }),
	removeDraft: (node: string) => call<void>('DELETE', `/entries/${id(node)}/draft`),
	revisions: (node: string) => call<{ revisions: Revision[] }>('GET', `/entries/${id(node)}/revisions`).then((r) => r.revisions),
	revision: (node: string, n: number) => call<EntryInput>('GET', `/entries/${id(node)}/revisions/${n}`),
	restore: (node: string, n: number, revision: number) => call<Entry>('POST', `/entries/${id(node)}/revisions/${n}/restore`, { revision }),
	backlinks: (node: string) => call<{ nodes: TreeNode[]; hidden: number }>('GET', `/entries/${id(node)}/backlinks`),
	preview: (markdown: string) => call<{ html: string }>('POST', '/preview', { markdown }).then((r) => r.html),

	library: () => call<{ items: LibraryItem[]; canEdit: boolean }>('GET', '/library'),
	saveLibraryItem: (item: string, b: LibraryInput) =>
		item ? call<LibraryItem>('PUT', `/library/${id(item)}`, b) : call<LibraryItem>('POST', '/library', b),
	removeLibraryItem: (item: string) => call<void>('DELETE', `/library/${id(item)}`),

	search: (query: SearchQuery) => call<{ hits: Hit[]; more: boolean }>('GET', `/search${params(query)}`),
	tags: () => call<{ tags: string[] }>('GET', '/tags').then((r) => r.tags),

	files: (query: FileQuery) => call<{ files: FileInfo[]; more: boolean; maxUpload: number }>('GET', `/files${params(query)}`),
	file: (file: string) => call<FileDetail>('GET', `/files/${id(file)}`),
	upload: (file: File, to: { folder?: string; entry?: string }, onprogress: (share: number) => void) =>
		upload(`/files${params({ name: file.name, ...to })}`, file, onprogress),
	uploadVersion: (target: string, file: File, onprogress: (share: number) => void) => upload(`/files/${id(target)}/versions`, file, onprogress),
	updateFile: (file: string, b: FileInput) => call<FileInfo>('PUT', `/files/${id(file)}`, b),
	removeFile: (file: string) => call<void>('DELETE', `/files/${id(file)}`),
	restoreFile: (file: string, n: number) => call<FileInfo>('POST', `/files/${id(file)}/versions/${n}/restore`),
	setFileText: (file: string, n: number, text: string) => call<void>('PUT', `/files/${id(file)}/versions/${n}/text`, { text }),
	previewFile: (file: string, version: number) => call<FilePreview>('GET', `/files/${id(file)}/preview${params({ version })}`),
	fileFolders: () => call<{ folders: FileFolder[]; canEdit: boolean }>('GET', '/file-folders'),
	saveFileFolder: (folder: string, parentId: string, title: string) =>
		folder ? call<FileFolder>('PUT', `/file-folders/${id(folder)}`, { parentId, title }) : call<FileFolder>('POST', '/file-folders', { parentId, title }),
	removeFileFolder: (folder: string) => call<void>('DELETE', `/file-folders/${id(folder)}`),

	types: () => call<{ types: EntryType[] }>('GET', '/types').then((r) => r.types),
	createType: (t: TypeInput) => call<EntryType>('POST', '/types', t),
	updateType: (type: string, t: TypeInput) => call<EntryType>('PUT', `/types/${id(type)}`, t),
	removeType: (type: string) => call<void>('DELETE', `/types/${id(type)}`),

	entries: (query: EntryQuery) => call<{ items: ListedEntry[]; total: number }>('GET', `/entries${params(query)}`),
	changes: (query: EntryQuery) => call<{ changes: Change[]; more: boolean }>('GET', `/changes${params(query)}`),
	setStatus: (node: string, status: string) => call<void>('PUT', `/entries/${id(node)}/status`, { status }),
	networks: () => call<Networks>('GET', '/networks'),
	racks: () => call<{ racks: Rack[] }>('GET', '/racks').then((r) => r.racks),
	place: (node: string, rackId: string, p: Placement) => call<void>('PUT', `/entries/${id(node)}/placement`, { rackId, ...p }),
	unplace: (node: string) => call<void>('DELETE', `/entries/${id(node)}/placement`),

	graph: (query: { root?: string; depth?: number; isolated?: boolean }) => call<GraphData>('GET', `/graph${params(query)}`),
	savePositions: (root: string, positions: { id: string; x: number; y: number }[]) => call<void>('PUT', '/graph/positions', { root, positions }),
	createRelation: (r: { sourceId: string; targetId: string; type: RelationType; note?: string }) => call<Relation>('POST', '/relations', r),
	setRelationNote: (relation: string, note: string) => call<void>('PATCH', `/relations/${id(relation)}`, { note }),
	removeRelation: (relation: string) => call<void>('DELETE', `/relations/${id(relation)}`),
	impact: (node: string) => call<Impact>('GET', `/entries/${id(node)}/impact`),

	topology: () => call<Topology>('GET', '/topology'),
	cables: (node: string) => call<{ cables: EntryCable[] }>('GET', `/entries/${id(node)}/cables`).then((r) => r.cables),
	createCable: (c: CableInput) => call<Cable>('POST', '/cables', c),
	updateCable: (cable: string, c: CableInput) => call<Cable>('PUT', `/cables/${id(cable)}`, c),
	removeCable: (cable: string) => call<void>('DELETE', `/cables/${id(cable)}`),
	cableImpact: (cable: string) => call<Impact>('GET', `/cables/${id(cable)}/impact`),
	path: (node: string) => call<NetPath>('GET', `/entries/${id(node)}/path`),
	bootOrder: () => call<BootOrder>('GET', '/boot-order'),
	handbook: (query: { tag?: string; identifiers?: boolean }) => call<Handbook>('GET', `/handbook${params(query)}`),
	reserve: (network: string, ip: string, purpose: string) => call<void>('PUT', `/networks/${id(network)}/reservations/${id(ip)}`, { purpose }),
	release: (network: string, ip: string) => call<void>('DELETE', `/networks/${id(network)}/reservations/${id(ip)}`),

	views: () => call<{ views: SavedView[]; pinned: string[]; canShare: boolean }>('GET', '/views'),
	saveView: (view: string, v: ViewInput) => (view ? call<SavedView>('PUT', `/views/${id(view)}`, v) : call<SavedView>('POST', '/views', v)),
	removeView: (view: string) => call<void>('DELETE', `/views/${id(view)}`),
	saveDashboard: (viewIds: string[]) => call<void>('PUT', '/dashboard', { viewIds })
};

export const exportUrl = (node: string, format: 'markdown' | 'html' | 'pdf') => `/api/v1/entries/${id(node)}/export?format=${format}`;
export const archiveUrl = (node: string, format: 'markdown' | 'html') => `/api/v1/export${params({ node, format })}`;
export const csvUrl = (query: Partial<ViewFilter> & { sort?: string; desc?: boolean; columns?: string; separator: string; language: string }) => `/api/v1/entries.csv${params(query)}`;
export const contentUrl = (file: string, version = 0, download = false) => `/api/v1/files/${id(file)}/content${params({ version, download })}`;
