// THIS FILE IS GENERATED, DO NOT EDIT!

import { gql } from 'apollo-angular';
import { Injectable } from '@angular/core';
import * as Apollo from 'apollo-angular';
export type Maybe<T> = T | null;
export type InputMaybe<T> = Maybe<T>;
export type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };
export type MakeOptional<T, K extends keyof T> = Omit<T, K> & { [SubKey in K]?: Maybe<T[SubKey]> };
export type MakeMaybe<T, K extends keyof T> = Omit<T, K> & { [SubKey in K]: Maybe<T[SubKey]> };
export type MakeEmpty<T extends { [key: string]: unknown }, K extends keyof T> = { [_ in K]?: never };
export type Incremental<T> = T | { [P in keyof T]?: P extends ' $fragmentName' | '__typename' ? T[P] : never };
/** All built-in and custom scalars, mapped to their actual values */
export type Scalars = {
  ID: { input: string; output: string; }
  String: { input: string; output: string; }
  Boolean: { input: boolean; output: boolean; }
  Int: { input: number; output: number; }
  Float: { input: number; output: number; }
  Date: { input: string; output: string; }
  DateTime: { input: string; output: string; }
  Duration: { input: string; output: string; }
  Hash20: { input: string; output: string; }
  Void: { input: void; output: void; }
  Year: { input: number; output: number; }
};

export type AuthApiKey = {
  __typename?: 'AuthAPIKey';
  createdAt: Scalars['DateTime']['output'];
  expiresAt?: Maybe<Scalars['DateTime']['output']>;
  id: Scalars['ID']['output'];
  keyPrefix: Scalars['String']['output'];
  lastUsedAt?: Maybe<Scalars['DateTime']['output']>;
  name: Scalars['String']['output'];
  role: AuthRole;
  userId: Scalars['ID']['output'];
  username: Scalars['String']['output'];
};

export type AuthCreateApiKeyInput = {
  expiresAt?: InputMaybe<Scalars['DateTime']['input']>;
  name: Scalars['String']['input'];
  role: AuthRole;
};

export type AuthCreateApiKeyResult = {
  __typename?: 'AuthCreateAPIKeyResult';
  apiKey: AuthApiKey;
  token: Scalars['String']['output'];
};

export type AuthCreateUserInput = {
  password: Scalars['String']['input'];
  role: AuthRole;
  username: Scalars['String']['input'];
};

export type AuthLoginResult = {
  __typename?: 'AuthLoginResult';
  token: Scalars['String']['output'];
  user: AuthUser;
};

export type AuthMe = {
  __typename?: 'AuthMe';
  authMethod: Scalars['String']['output'];
  authenticated: Scalars['Boolean']['output'];
  role: Scalars['String']['output'];
  user?: Maybe<AuthUser>;
  username: Scalars['String']['output'];
};

export type AuthMutation = {
  __typename?: 'AuthMutation';
  changePassword?: Maybe<Scalars['Void']['output']>;
  createAPIKey: AuthCreateApiKeyResult;
  createUser: AuthUser;
  deleteAPIKey?: Maybe<Scalars['Void']['output']>;
  deleteUser?: Maybe<Scalars['Void']['output']>;
  login: AuthLoginResult;
  setupInitialAdmin: AuthLoginResult;
  updateUser: AuthUser;
};


export type AuthMutationChangePasswordArgs = {
  currentPassword: Scalars['String']['input'];
  newPassword: Scalars['String']['input'];
};


export type AuthMutationCreateApiKeyArgs = {
  input: AuthCreateApiKeyInput;
};


export type AuthMutationCreateUserArgs = {
  input: AuthCreateUserInput;
};


export type AuthMutationDeleteApiKeyArgs = {
  id: Scalars['ID']['input'];
};


export type AuthMutationDeleteUserArgs = {
  id: Scalars['ID']['input'];
};


export type AuthMutationLoginArgs = {
  password: Scalars['String']['input'];
  username: Scalars['String']['input'];
};


export type AuthMutationSetupInitialAdminArgs = {
  password: Scalars['String']['input'];
  username: Scalars['String']['input'];
};


export type AuthMutationUpdateUserArgs = {
  input: AuthUpdateUserInput;
};

export type AuthQuery = {
  __typename?: 'AuthQuery';
  apiKeys: Array<AuthApiKey>;
  me: AuthMe;
  status: AuthStatus;
  users: Array<AuthUser>;
};


export type AuthQueryApiKeysArgs = {
  allUsers?: InputMaybe<Scalars['Boolean']['input']>;
};

export type AuthRole =
  | 'admin'
  | 'read_only';

export type AuthStatus = {
  __typename?: 'AuthStatus';
  allowAnonymousRead: Scalars['Boolean']['output'];
  enabled: Scalars['Boolean']['output'];
  hasUsers: Scalars['Boolean']['output'];
  proxyEnabled: Scalars['Boolean']['output'];
};

export type AuthUpdateUserInput = {
  enabled?: InputMaybe<Scalars['Boolean']['input']>;
  id: Scalars['ID']['input'];
  role?: InputMaybe<AuthRole>;
};

export type AuthUser = {
  __typename?: 'AuthUser';
  createdAt: Scalars['DateTime']['output'];
  enabled: Scalars['Boolean']['output'];
  id: Scalars['ID']['output'];
  role: AuthRole;
  updatedAt: Scalars['DateTime']['output'];
  username: Scalars['String']['output'];
};

export type BittorrentClientInfo = {
  __typename?: 'BittorrentClientInfo';
  configured: Scalars['Boolean']['output'];
  defaultCategory: Scalars['String']['output'];
  defaultPaused: Scalars['Boolean']['output'];
  defaultSavePath: Scalars['String']['output'];
  enabled: Scalars['Boolean']['output'];
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
  url: Scalars['String']['output'];
};

export type BittorrentMutation = {
  __typename?: 'BittorrentMutation';
  sendTorrents: BittorrentSendResult;
  testClient: BittorrentTestResult;
};


export type BittorrentMutationSendTorrentsArgs = {
  input: BittorrentSendInput;
};


export type BittorrentMutationTestClientArgs = {
  clientId: Scalars['String']['input'];
};

export type BittorrentQuery = {
  __typename?: 'BittorrentQuery';
  clients: Array<BittorrentClientInfo>;
};

export type BittorrentSendInput = {
  category?: InputMaybe<Scalars['String']['input']>;
  clientId: Scalars['String']['input'];
  infoHashes: Array<Scalars['Hash20']['input']>;
  paused?: InputMaybe<Scalars['Boolean']['input']>;
  savePath?: InputMaybe<Scalars['String']['input']>;
};

export type BittorrentSendItemResult = {
  __typename?: 'BittorrentSendItemResult';
  error?: Maybe<Scalars['String']['output']>;
  infoHash: Scalars['Hash20']['output'];
  ok: Scalars['Boolean']['output'];
};

export type BittorrentSendResult = {
  __typename?: 'BittorrentSendResult';
  client: Scalars['String']['output'];
  failed: Scalars['Int']['output'];
  items: Array<BittorrentSendItemResult>;
  sent: Scalars['Int']['output'];
};

export type BittorrentTestResult = {
  __typename?: 'BittorrentTestResult';
  error?: Maybe<Scalars['String']['output']>;
  ok: Scalars['Boolean']['output'];
  version: Scalars['String']['output'];
};

export type Content = {
  __typename?: 'Content';
  adult?: Maybe<Scalars['Boolean']['output']>;
  attributes: Array<ContentAttribute>;
  collections: Array<ContentCollection>;
  createdAt: Scalars['DateTime']['output'];
  externalLinks: Array<ExternalLink>;
  id: Scalars['String']['output'];
  metadataSource: MetadataSource;
  originalLanguage?: Maybe<LanguageInfo>;
  originalTitle?: Maybe<Scalars['String']['output']>;
  overview?: Maybe<Scalars['String']['output']>;
  popularity?: Maybe<Scalars['Float']['output']>;
  releaseDate?: Maybe<Scalars['Date']['output']>;
  releaseYear?: Maybe<Scalars['Year']['output']>;
  runtime?: Maybe<Scalars['Int']['output']>;
  source: Scalars['String']['output'];
  title: Scalars['String']['output'];
  type: ContentType;
  updatedAt: Scalars['DateTime']['output'];
  voteAverage?: Maybe<Scalars['Float']['output']>;
  voteCount?: Maybe<Scalars['Int']['output']>;
};

export type ContentAttribute = {
  __typename?: 'ContentAttribute';
  createdAt: Scalars['DateTime']['output'];
  key: Scalars['String']['output'];
  metadataSource: MetadataSource;
  source: Scalars['String']['output'];
  updatedAt: Scalars['DateTime']['output'];
  value: Scalars['String']['output'];
};

export type ContentCollection = {
  __typename?: 'ContentCollection';
  createdAt: Scalars['DateTime']['output'];
  id: Scalars['String']['output'];
  metadataSource: MetadataSource;
  name: Scalars['String']['output'];
  source: Scalars['String']['output'];
  type: Scalars['String']['output'];
  updatedAt: Scalars['DateTime']['output'];
};

export type ContentType =
  | 'audiobook'
  | 'comic'
  | 'ebook'
  | 'game'
  | 'movie'
  | 'music'
  | 'software'
  | 'tv_show'
  | 'xxx';

export type ContentTypeAgg = {
  __typename?: 'ContentTypeAgg';
  count: Scalars['Int']['output'];
  isEstimate: Scalars['Boolean']['output'];
  label: Scalars['String']['output'];
  value?: Maybe<ContentType>;
};

export type ContentTypeFacetInput = {
  aggregate?: InputMaybe<Scalars['Boolean']['input']>;
  filter?: InputMaybe<Array<InputMaybe<ContentType>>>;
};

export type DateTimeRangeInput = {
  from?: InputMaybe<Scalars['DateTime']['input']>;
  to?: InputMaybe<Scalars['DateTime']['input']>;
};

export type Episodes = {
  __typename?: 'Episodes';
  label: Scalars['String']['output'];
  seasons: Array<Season>;
};

export type ExternalLink = {
  __typename?: 'ExternalLink';
  metadataSource: MetadataSource;
  url: Scalars['String']['output'];
};

export type FacetLogic =
  | 'and'
  | 'or';

export type FileType =
  | 'archive'
  | 'audio'
  | 'data'
  | 'document'
  | 'image'
  | 'software'
  | 'subtitles'
  | 'video';

export type FilesStatus =
  | 'multi'
  | 'no_info'
  | 'over_threshold'
  | 'single';

export type GenreAgg = {
  __typename?: 'GenreAgg';
  count: Scalars['Int']['output'];
  isEstimate: Scalars['Boolean']['output'];
  label: Scalars['String']['output'];
  value: Scalars['String']['output'];
};

export type GenreFacetInput = {
  aggregate?: InputMaybe<Scalars['Boolean']['input']>;
  filter?: InputMaybe<Array<Scalars['String']['input']>>;
  logic?: InputMaybe<FacetLogic>;
};

export type HealthCheck = {
  __typename?: 'HealthCheck';
  error?: Maybe<Scalars['String']['output']>;
  key: Scalars['String']['output'];
  status: HealthStatus;
  timestamp: Scalars['DateTime']['output'];
};

export type HealthQuery = {
  __typename?: 'HealthQuery';
  checks: Array<HealthCheck>;
  status: HealthStatus;
};

export type HealthStatus =
  | 'down'
  | 'inactive'
  | 'unknown'
  | 'up';

export type IntRangeInput = {
  max?: InputMaybe<Scalars['Int']['input']>;
  min?: InputMaybe<Scalars['Int']['input']>;
};

export type Language =
  | 'af'
  | 'ar'
  | 'az'
  | 'be'
  | 'bg'
  | 'bs'
  | 'ca'
  | 'ce'
  | 'co'
  | 'cs'
  | 'cy'
  | 'da'
  | 'de'
  | 'el'
  | 'en'
  | 'es'
  | 'et'
  | 'eu'
  | 'fa'
  | 'fi'
  | 'fr'
  | 'he'
  | 'hi'
  | 'hr'
  | 'hu'
  | 'hy'
  | 'id'
  | 'is'
  | 'it'
  | 'ja'
  | 'ka'
  | 'ko'
  | 'ku'
  | 'lt'
  | 'lv'
  | 'mi'
  | 'mk'
  | 'ml'
  | 'mn'
  | 'ms'
  | 'mt'
  | 'nl'
  | 'no'
  | 'pl'
  | 'pt'
  | 'ro'
  | 'ru'
  | 'sa'
  | 'sk'
  | 'sl'
  | 'sm'
  | 'so'
  | 'sr'
  | 'sv'
  | 'ta'
  | 'th'
  | 'tr'
  | 'uk'
  | 'vi'
  | 'yi'
  | 'zh'
  | 'zu';

export type LanguageAgg = {
  __typename?: 'LanguageAgg';
  count: Scalars['Int']['output'];
  isEstimate: Scalars['Boolean']['output'];
  label: Scalars['String']['output'];
  value: Language;
};

export type LanguageFacetInput = {
  aggregate?: InputMaybe<Scalars['Boolean']['input']>;
  filter?: InputMaybe<Array<Language>>;
};

export type LanguageInfo = {
  __typename?: 'LanguageInfo';
  id: Scalars['String']['output'];
  name: Scalars['String']['output'];
};

export type MetadataSource = {
  __typename?: 'MetadataSource';
  key: Scalars['String']['output'];
  name: Scalars['String']['output'];
};

export type MetricsBucketDuration =
  | 'day'
  | 'hour'
  | 'minute';

export type Mutation = {
  __typename?: 'Mutation';
  auth: AuthMutation;
  bittorrent: BittorrentMutation;
  prowlarr: ProwlarrMutation;
  queue: QueueMutation;
  rssFeed: RssFeedMutation;
  savedSearch: SavedSearchMutation;
  torrent: TorrentMutation;
};

export type ProwlarrIndexerState = {
  __typename?: 'ProwlarrIndexerState';
  indexerId: Scalars['Int']['output'];
  lastError?: Maybe<Scalars['String']['output']>;
  lastGuid?: Maybe<Scalars['String']['output']>;
  lastItemCount: Scalars['Int']['output'];
  lastPubDate?: Maybe<Scalars['DateTime']['output']>;
  lastSyncedAt?: Maybe<Scalars['DateTime']['output']>;
  name: Scalars['String']['output'];
  slug: Scalars['String']['output'];
  totalImported: Scalars['Int']['output'];
  updatedAt: Scalars['DateTime']['output'];
};

export type ProwlarrMutation = {
  __typename?: 'ProwlarrMutation';
  syncNow: ProwlarrSyncResult;
};


export type ProwlarrMutationSyncNowArgs = {
  indexerId?: InputMaybe<Scalars['Int']['input']>;
};

export type ProwlarrQuery = {
  __typename?: 'ProwlarrQuery';
  status: ProwlarrStatus;
};

export type ProwlarrStatus = {
  __typename?: 'ProwlarrStatus';
  configured: Scalars['Boolean']['output'];
  enabled: Scalars['Boolean']['output'];
  indexers: Array<ProwlarrIndexerState>;
  pollIntervalSeconds: Scalars['Int']['output'];
  syncing: Scalars['Boolean']['output'];
  url: Scalars['String']['output'];
};

export type ProwlarrSyncResult = {
  __typename?: 'ProwlarrSyncResult';
  alreadyRunning: Scalars['Boolean']['output'];
  errors: Array<Scalars['String']['output']>;
  failed: Scalars['Int']['output'];
  imported: Scalars['Int']['output'];
  indexersFailed: Scalars['Int']['output'];
  indexersSynced: Scalars['Int']['output'];
  itemsFound: Scalars['Int']['output'];
  started: Scalars['Boolean']['output'];
};

export type Query = {
  __typename?: 'Query';
  auth: AuthQuery;
  bittorrent: BittorrentQuery;
  health: HealthQuery;
  prowlarr: ProwlarrQuery;
  queue: QueueQuery;
  rssFeed: RssFeedQuery;
  savedSearch: SavedSearchQuery;
  torrent: TorrentQuery;
  torrentContent: TorrentContentQuery;
  version: Scalars['String']['output'];
  workers: WorkersQuery;
};

export type QueueEnqueueReprocessTorrentsBatchInput = {
  apisDisabled?: InputMaybe<Scalars['Boolean']['input']>;
  batchSize?: InputMaybe<Scalars['Int']['input']>;
  chunkSize?: InputMaybe<Scalars['Int']['input']>;
  classifierRematch?: InputMaybe<Scalars['Boolean']['input']>;
  classifierWorkflow?: InputMaybe<Scalars['String']['input']>;
  contentTypes?: InputMaybe<Array<InputMaybe<ContentType>>>;
  localSearchDisabled?: InputMaybe<Scalars['Boolean']['input']>;
  orphans?: InputMaybe<Scalars['Boolean']['input']>;
  purge?: InputMaybe<Scalars['Boolean']['input']>;
};

export type QueueJob = {
  __typename?: 'QueueJob';
  createdAt: Scalars['DateTime']['output'];
  error?: Maybe<Scalars['String']['output']>;
  id: Scalars['ID']['output'];
  maxRetries: Scalars['Int']['output'];
  payload: Scalars['String']['output'];
  priority: Scalars['Int']['output'];
  queue: Scalars['String']['output'];
  ranAt?: Maybe<Scalars['DateTime']['output']>;
  retries: Scalars['Int']['output'];
  runAfter: Scalars['DateTime']['output'];
  status: QueueJobStatus;
};

export type QueueJobQueueAgg = {
  __typename?: 'QueueJobQueueAgg';
  count: Scalars['Int']['output'];
  label: Scalars['String']['output'];
  value: Scalars['String']['output'];
};

export type QueueJobQueueFacetInput = {
  aggregate?: InputMaybe<Scalars['Boolean']['input']>;
  filter?: InputMaybe<Array<Scalars['String']['input']>>;
};

export type QueueJobStatus =
  | 'failed'
  | 'pending'
  | 'processed'
  | 'retry';

export type QueueJobStatusAgg = {
  __typename?: 'QueueJobStatusAgg';
  count: Scalars['Int']['output'];
  label: Scalars['String']['output'];
  value: QueueJobStatus;
};

export type QueueJobStatusFacetInput = {
  aggregate?: InputMaybe<Scalars['Boolean']['input']>;
  filter?: InputMaybe<Array<QueueJobStatus>>;
};

export type QueueJobsAggregations = {
  __typename?: 'QueueJobsAggregations';
  queue?: Maybe<Array<QueueJobQueueAgg>>;
  status?: Maybe<Array<QueueJobStatusAgg>>;
};

export type QueueJobsFacetsInput = {
  queue?: InputMaybe<QueueJobQueueFacetInput>;
  status?: InputMaybe<QueueJobStatusFacetInput>;
};

export type QueueJobsOrderByField =
  | 'created_at'
  | 'priority'
  | 'ran_at';

export type QueueJobsOrderByInput = {
  descending?: InputMaybe<Scalars['Boolean']['input']>;
  field: QueueJobsOrderByField;
};

export type QueueJobsQueryInput = {
  facets?: InputMaybe<QueueJobsFacetsInput>;
  hasNextPage?: InputMaybe<Scalars['Boolean']['input']>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  offset?: InputMaybe<Scalars['Int']['input']>;
  orderBy?: InputMaybe<Array<QueueJobsOrderByInput>>;
  page?: InputMaybe<Scalars['Int']['input']>;
  queues?: InputMaybe<Array<Scalars['String']['input']>>;
  statuses?: InputMaybe<Array<QueueJobStatus>>;
  totalCount?: InputMaybe<Scalars['Boolean']['input']>;
};

export type QueueJobsQueryResult = {
  __typename?: 'QueueJobsQueryResult';
  aggregations: QueueJobsAggregations;
  hasNextPage?: Maybe<Scalars['Boolean']['output']>;
  items: Array<QueueJob>;
  totalCount: Scalars['Int']['output'];
};

export type QueueMetricsBucket = {
  __typename?: 'QueueMetricsBucket';
  count: Scalars['Int']['output'];
  createdAtBucket: Scalars['DateTime']['output'];
  latency?: Maybe<Scalars['Duration']['output']>;
  queue: Scalars['String']['output'];
  ranAtBucket?: Maybe<Scalars['DateTime']['output']>;
  status: QueueJobStatus;
};

export type QueueMetricsQueryInput = {
  bucketDuration: MetricsBucketDuration;
  endTime?: InputMaybe<Scalars['DateTime']['input']>;
  queues?: InputMaybe<Array<Scalars['String']['input']>>;
  startTime?: InputMaybe<Scalars['DateTime']['input']>;
  statuses?: InputMaybe<Array<QueueJobStatus>>;
};

export type QueueMetricsQueryResult = {
  __typename?: 'QueueMetricsQueryResult';
  buckets: Array<QueueMetricsBucket>;
};

export type QueueMutation = {
  __typename?: 'QueueMutation';
  enqueueReprocessTorrentsBatch?: Maybe<Scalars['Void']['output']>;
  purgeJobs?: Maybe<Scalars['Void']['output']>;
};


export type QueueMutationEnqueueReprocessTorrentsBatchArgs = {
  input?: InputMaybe<QueueEnqueueReprocessTorrentsBatchInput>;
};


export type QueueMutationPurgeJobsArgs = {
  input: QueuePurgeJobsInput;
};

export type QueuePurgeJobsInput = {
  queues?: InputMaybe<Array<Scalars['String']['input']>>;
  statuses?: InputMaybe<Array<QueueJobStatus>>;
};

export type QueueQuery = {
  __typename?: 'QueueQuery';
  jobs: QueueJobsQueryResult;
  metrics: QueueMetricsQueryResult;
};


export type QueueQueryJobsArgs = {
  input: QueueJobsQueryInput;
};


export type QueueQueryMetricsArgs = {
  input: QueueMetricsQueryInput;
};

export type ReleaseYearAgg = {
  __typename?: 'ReleaseYearAgg';
  count: Scalars['Int']['output'];
  isEstimate: Scalars['Boolean']['output'];
  label: Scalars['String']['output'];
  value?: Maybe<Scalars['Year']['output']>;
};

export type ReleaseYearFacetInput = {
  aggregate?: InputMaybe<Scalars['Boolean']['input']>;
  filter?: InputMaybe<Array<InputMaybe<Scalars['Year']['input']>>>;
};

export type RssFeed = {
  __typename?: 'RssFeed';
  createdAt: Scalars['DateTime']['output'];
  defaultContentType?: Maybe<Scalars['String']['output']>;
  defaultTags: Array<Scalars['String']['output']>;
  enabled: Scalars['Boolean']['output'];
  fetchMetadata: Scalars['Boolean']['output'];
  hasHeaders: Scalars['Boolean']['output'];
  headerKeys: Array<Scalars['String']['output']>;
  id: Scalars['ID']['output'];
  lastError?: Maybe<Scalars['String']['output']>;
  lastItemCount: Scalars['Int']['output'];
  lastPolledAt?: Maybe<Scalars['DateTime']['output']>;
  name: Scalars['String']['output'];
  pollIntervalSeconds: Scalars['Int']['output'];
  sourceKey: Scalars['String']['output'];
  totalImported: Scalars['Int']['output'];
  updatedAt: Scalars['DateTime']['output'];
  url: Scalars['String']['output'];
};

export type RssFeedCreateInput = {
  defaultContentType?: InputMaybe<Scalars['String']['input']>;
  defaultTags?: InputMaybe<Array<Scalars['String']['input']>>;
  enabled?: InputMaybe<Scalars['Boolean']['input']>;
  fetchMetadata?: InputMaybe<Scalars['Boolean']['input']>;
  headers?: InputMaybe<Array<RssFeedHeaderInput>>;
  name: Scalars['String']['input'];
  pollIntervalSeconds?: InputMaybe<Scalars['Int']['input']>;
  sourceKey?: InputMaybe<Scalars['String']['input']>;
  url: Scalars['String']['input'];
};

export type RssFeedHeaderInput = {
  key: Scalars['String']['input'];
  value: Scalars['String']['input'];
};

export type RssFeedListResult = {
  __typename?: 'RssFeedListResult';
  items: Array<RssFeed>;
};

export type RssFeedMutation = {
  __typename?: 'RssFeedMutation';
  create: RssFeed;
  delete?: Maybe<Scalars['Void']['output']>;
  pollNow: RssFeedPollResult;
  testUrl: RssFeedTestResult;
  update: RssFeed;
};


export type RssFeedMutationCreateArgs = {
  input: RssFeedCreateInput;
};


export type RssFeedMutationDeleteArgs = {
  id: Scalars['ID']['input'];
};


export type RssFeedMutationPollNowArgs = {
  id: Scalars['ID']['input'];
};


export type RssFeedMutationTestUrlArgs = {
  input: RssFeedTestUrlInput;
};


export type RssFeedMutationUpdateArgs = {
  input: RssFeedUpdateInput;
};

export type RssFeedPollResult = {
  __typename?: 'RssFeedPollResult';
  error?: Maybe<Scalars['String']['output']>;
  failed: Scalars['Int']['output'];
  feed: RssFeed;
  imported: Scalars['Int']['output'];
  itemsFound: Scalars['Int']['output'];
  metadataPending: Scalars['Int']['output'];
};

export type RssFeedQuery = {
  __typename?: 'RssFeedQuery';
  list: RssFeedListResult;
};

export type RssFeedTestResult = {
  __typename?: 'RssFeedTestResult';
  error?: Maybe<Scalars['String']['output']>;
  itemsFound: Scalars['Int']['output'];
  ok: Scalars['Boolean']['output'];
  sampleTitles: Array<Scalars['String']['output']>;
};

export type RssFeedTestUrlInput = {
  headers?: InputMaybe<Array<RssFeedHeaderInput>>;
  url: Scalars['String']['input'];
};

export type RssFeedUpdateInput = {
  clearContentType?: InputMaybe<Scalars['Boolean']['input']>;
  clearHeaders?: InputMaybe<Scalars['Boolean']['input']>;
  defaultContentType?: InputMaybe<Scalars['String']['input']>;
  defaultTags?: InputMaybe<Array<Scalars['String']['input']>>;
  enabled?: InputMaybe<Scalars['Boolean']['input']>;
  fetchMetadata?: InputMaybe<Scalars['Boolean']['input']>;
  headers?: InputMaybe<Array<RssFeedHeaderInput>>;
  id: Scalars['ID']['input'];
  name?: InputMaybe<Scalars['String']['input']>;
  pollIntervalSeconds?: InputMaybe<Scalars['Int']['input']>;
  sourceKey?: InputMaybe<Scalars['String']['input']>;
  url?: InputMaybe<Scalars['String']['input']>;
};

export type SavedSearch = {
  __typename?: 'SavedSearch';
  createdAt: Scalars['DateTime']['output'];
  feedEnabled: Scalars['Boolean']['output'];
  feedLimit: Scalars['Int']['output'];
  id: Scalars['ID']['output'];
  name: Scalars['String']['output'];
  queryParams: SavedSearchParams;
  slug: Scalars['String']['output'];
  updatedAt: Scalars['DateTime']['output'];
};

export type SavedSearchCreateInput = {
  feedEnabled?: InputMaybe<Scalars['Boolean']['input']>;
  feedLimit?: InputMaybe<Scalars['Int']['input']>;
  name: Scalars['String']['input'];
  queryParams: SavedSearchParamsInput;
  slug?: InputMaybe<Scalars['String']['input']>;
};

export type SavedSearchFacets = {
  __typename?: 'SavedSearchFacets';
  fileType?: Maybe<Array<Scalars['String']['output']>>;
  genre?: Maybe<Array<Scalars['String']['output']>>;
  language?: Maybe<Array<Scalars['String']['output']>>;
  torrentSource?: Maybe<Array<Scalars['String']['output']>>;
  torrentTag?: Maybe<Array<Scalars['String']['output']>>;
  videoResolution?: Maybe<Array<Scalars['String']['output']>>;
  videoSource?: Maybe<Array<Scalars['String']['output']>>;
};

export type SavedSearchFacetsInput = {
  fileType?: InputMaybe<Array<Scalars['String']['input']>>;
  genre?: InputMaybe<Array<Scalars['String']['input']>>;
  language?: InputMaybe<Array<Scalars['String']['input']>>;
  torrentSource?: InputMaybe<Array<Scalars['String']['input']>>;
  torrentTag?: InputMaybe<Array<Scalars['String']['input']>>;
  videoResolution?: InputMaybe<Array<Scalars['String']['input']>>;
  videoSource?: InputMaybe<Array<Scalars['String']['input']>>;
};

export type SavedSearchIntRange = {
  __typename?: 'SavedSearchIntRange';
  max?: Maybe<Scalars['Int']['output']>;
  min?: Maybe<Scalars['Int']['output']>;
};

export type SavedSearchListResult = {
  __typename?: 'SavedSearchListResult';
  items: Array<SavedSearch>;
};

export type SavedSearchMutation = {
  __typename?: 'SavedSearchMutation';
  create: SavedSearch;
  delete?: Maybe<Scalars['Void']['output']>;
  update: SavedSearch;
};


export type SavedSearchMutationCreateArgs = {
  input: SavedSearchCreateInput;
};


export type SavedSearchMutationDeleteArgs = {
  id: Scalars['ID']['input'];
};


export type SavedSearchMutationUpdateArgs = {
  input: SavedSearchUpdateInput;
};

export type SavedSearchOrderBy = {
  __typename?: 'SavedSearchOrderBy';
  descending: Scalars['Boolean']['output'];
  field: TorrentContentOrderByField;
};

export type SavedSearchParams = {
  __typename?: 'SavedSearchParams';
  contentType?: Maybe<Scalars['String']['output']>;
  facets: SavedSearchFacets;
  orderBy?: Maybe<SavedSearchOrderBy>;
  partialMatch?: Maybe<Scalars['Boolean']['output']>;
  publishedRange?: Maybe<SavedSearchPublishedRange>;
  queryString?: Maybe<Scalars['String']['output']>;
  searchScope?: Maybe<TorrentContentSearchScope>;
  seedersRange?: Maybe<SavedSearchIntRange>;
  sizeRange?: Maybe<SavedSearchIntRange>;
};

export type SavedSearchParamsInput = {
  contentType?: InputMaybe<Scalars['String']['input']>;
  facets?: InputMaybe<SavedSearchFacetsInput>;
  orderBy?: InputMaybe<TorrentContentOrderByInput>;
  partialMatch?: InputMaybe<Scalars['Boolean']['input']>;
  publishedRange?: InputMaybe<SavedSearchPublishedRangeInput>;
  queryString?: InputMaybe<Scalars['String']['input']>;
  searchScope?: InputMaybe<TorrentContentSearchScope>;
  seedersRange?: InputMaybe<IntRangeInput>;
  sizeRange?: InputMaybe<IntRangeInput>;
};

export type SavedSearchPublishedRange = {
  __typename?: 'SavedSearchPublishedRange';
  from?: Maybe<Scalars['String']['output']>;
  preset?: Maybe<Scalars['String']['output']>;
  to?: Maybe<Scalars['String']['output']>;
};

export type SavedSearchPublishedRangeInput = {
  from?: InputMaybe<Scalars['String']['input']>;
  preset?: InputMaybe<Scalars['String']['input']>;
  to?: InputMaybe<Scalars['String']['input']>;
};

export type SavedSearchQuery = {
  __typename?: 'SavedSearchQuery';
  list: SavedSearchListResult;
};

export type SavedSearchUpdateInput = {
  feedEnabled?: InputMaybe<Scalars['Boolean']['input']>;
  feedLimit?: InputMaybe<Scalars['Int']['input']>;
  id: Scalars['ID']['input'];
  name?: InputMaybe<Scalars['String']['input']>;
  queryParams?: InputMaybe<SavedSearchParamsInput>;
  slug?: InputMaybe<Scalars['String']['input']>;
};

export type Season = {
  __typename?: 'Season';
  episodes?: Maybe<Array<Scalars['Int']['output']>>;
  season: Scalars['Int']['output'];
};

export type SuggestTagsQueryInput = {
  exclusions?: InputMaybe<Array<Scalars['String']['input']>>;
  prefix?: InputMaybe<Scalars['String']['input']>;
};

export type SuggestedTag = {
  __typename?: 'SuggestedTag';
  count: Scalars['Int']['output'];
  name: Scalars['String']['output'];
};

export type Torrent = {
  __typename?: 'Torrent';
  createdAt: Scalars['DateTime']['output'];
  extension?: Maybe<Scalars['String']['output']>;
  fileType?: Maybe<FileType>;
  fileTypes?: Maybe<Array<FileType>>;
  files?: Maybe<Array<TorrentFile>>;
  filesCount?: Maybe<Scalars['Int']['output']>;
  filesStatus: FilesStatus;
  hasFilesInfo: Scalars['Boolean']['output'];
  infoHash: Scalars['Hash20']['output'];
  leechers?: Maybe<Scalars['Int']['output']>;
  magnetUri: Scalars['String']['output'];
  name: Scalars['String']['output'];
  seeders?: Maybe<Scalars['Int']['output']>;
  singleFile?: Maybe<Scalars['Boolean']['output']>;
  size: Scalars['Int']['output'];
  sources: Array<TorrentSourceInfo>;
  tagNames: Array<Scalars['String']['output']>;
  updatedAt: Scalars['DateTime']['output'];
};

export type TorrentBulkActionResult = {
  __typename?: 'TorrentBulkActionResult';
  affectedCount: Scalars['Int']['output'];
};

export type TorrentContent = {
  __typename?: 'TorrentContent';
  content?: Maybe<Content>;
  contentId?: Maybe<Scalars['String']['output']>;
  contentSource?: Maybe<Scalars['String']['output']>;
  contentType?: Maybe<ContentType>;
  createdAt: Scalars['DateTime']['output'];
  episodes?: Maybe<Episodes>;
  id: Scalars['ID']['output'];
  infoHash: Scalars['Hash20']['output'];
  languages?: Maybe<Array<LanguageInfo>>;
  leechers?: Maybe<Scalars['Int']['output']>;
  matchedFiles?: Maybe<Array<TorrentFile>>;
  matchedFilesCount: Scalars['Int']['output'];
  peersUpdatedAt?: Maybe<Scalars['DateTime']['output']>;
  publishedAt: Scalars['DateTime']['output'];
  releaseGroup?: Maybe<Scalars['String']['output']>;
  seeders?: Maybe<Scalars['Int']['output']>;
  title: Scalars['String']['output'];
  torrent: Torrent;
  updatedAt: Scalars['DateTime']['output'];
  video3d?: Maybe<Video3D>;
  videoCodec?: Maybe<VideoCodec>;
  videoModifier?: Maybe<VideoModifier>;
  videoResolution?: Maybe<VideoResolution>;
  videoSource?: Maybe<VideoSource>;
};

export type TorrentContentAggregations = {
  __typename?: 'TorrentContentAggregations';
  contentType?: Maybe<Array<ContentTypeAgg>>;
  genre?: Maybe<Array<GenreAgg>>;
  language?: Maybe<Array<LanguageAgg>>;
  releaseYear?: Maybe<Array<ReleaseYearAgg>>;
  torrentFileType?: Maybe<Array<TorrentFileTypeAgg>>;
  torrentSource?: Maybe<Array<TorrentSourceAgg>>;
  torrentTag?: Maybe<Array<TorrentTagAgg>>;
  videoResolution?: Maybe<Array<VideoResolutionAgg>>;
  videoSource?: Maybe<Array<VideoSourceAgg>>;
};

export type TorrentContentFacetsInput = {
  contentType?: InputMaybe<ContentTypeFacetInput>;
  genre?: InputMaybe<GenreFacetInput>;
  language?: InputMaybe<LanguageFacetInput>;
  releaseYear?: InputMaybe<ReleaseYearFacetInput>;
  torrentFileType?: InputMaybe<TorrentFileTypeFacetInput>;
  torrentSource?: InputMaybe<TorrentSourceFacetInput>;
  torrentTag?: InputMaybe<TorrentTagFacetInput>;
  videoResolution?: InputMaybe<VideoResolutionFacetInput>;
  videoSource?: InputMaybe<VideoSourceFacetInput>;
};

export type TorrentContentOrderByField =
  | 'files_count'
  | 'info_hash'
  | 'leechers'
  | 'name'
  | 'published_at'
  | 'relevance'
  | 'seeders'
  | 'size'
  | 'updated_at';

export type TorrentContentOrderByInput = {
  descending?: InputMaybe<Scalars['Boolean']['input']>;
  field: TorrentContentOrderByField;
};

export type TorrentContentQuery = {
  __typename?: 'TorrentContentQuery';
  search: TorrentContentSearchResult;
};


export type TorrentContentQuerySearchArgs = {
  input: TorrentContentSearchQueryInput;
};

export type TorrentContentSearchQueryInput = {
  aggregationBudget?: InputMaybe<Scalars['Float']['input']>;
  cached?: InputMaybe<Scalars['Boolean']['input']>;
  facets?: InputMaybe<TorrentContentFacetsInput>;
  /** hasNextPage if true, the search result will include the hasNextPage field, indicating if there are more results to fetch */
  hasNextPage?: InputMaybe<Scalars['Boolean']['input']>;
  infoHashes?: InputMaybe<Array<Scalars['Hash20']['input']>>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  offset?: InputMaybe<Scalars['Int']['input']>;
  orderBy?: InputMaybe<Array<TorrentContentOrderByInput>>;
  page?: InputMaybe<Scalars['Int']['input']>;
  partialMatch?: InputMaybe<Scalars['Boolean']['input']>;
  publishedAtRange?: InputMaybe<DateTimeRangeInput>;
  queryString?: InputMaybe<Scalars['String']['input']>;
  searchScope?: InputMaybe<TorrentContentSearchScope>;
  seedersRange?: InputMaybe<IntRangeInput>;
  sizeRange?: InputMaybe<IntRangeInput>;
  totalCount?: InputMaybe<Scalars['Boolean']['input']>;
};

export type TorrentContentSearchResult = {
  __typename?: 'TorrentContentSearchResult';
  aggregations: TorrentContentAggregations;
  /** hasNextPage is true if there are more results to fetch */
  hasNextPage?: Maybe<Scalars['Boolean']['output']>;
  items: Array<TorrentContent>;
  totalCount: Scalars['Int']['output'];
  totalCountIsEstimate: Scalars['Boolean']['output'];
};

export type TorrentContentSearchScope =
  | 'all'
  | 'files'
  | 'name';

export type TorrentFile = {
  __typename?: 'TorrentFile';
  createdAt: Scalars['DateTime']['output'];
  extension?: Maybe<Scalars['String']['output']>;
  fileType?: Maybe<FileType>;
  index: Scalars['Int']['output'];
  infoHash: Scalars['Hash20']['output'];
  path: Scalars['String']['output'];
  size: Scalars['Int']['output'];
  updatedAt: Scalars['DateTime']['output'];
};

export type TorrentFileTypeAgg = {
  __typename?: 'TorrentFileTypeAgg';
  count: Scalars['Int']['output'];
  isEstimate: Scalars['Boolean']['output'];
  label: Scalars['String']['output'];
  value: FileType;
};

export type TorrentFileTypeFacetInput = {
  aggregate?: InputMaybe<Scalars['Boolean']['input']>;
  filter?: InputMaybe<Array<FileType>>;
  logic?: InputMaybe<FacetLogic>;
};

export type TorrentFilesOrderByField =
  | 'extension'
  | 'index'
  | 'path'
  | 'size';

export type TorrentFilesOrderByInput = {
  descending?: InputMaybe<Scalars['Boolean']['input']>;
  field: TorrentFilesOrderByField;
};

export type TorrentFilesQueryInput = {
  cached?: InputMaybe<Scalars['Boolean']['input']>;
  hasNextPage?: InputMaybe<Scalars['Boolean']['input']>;
  infoHashes?: InputMaybe<Array<Scalars['Hash20']['input']>>;
  limit?: InputMaybe<Scalars['Int']['input']>;
  offset?: InputMaybe<Scalars['Int']['input']>;
  orderBy?: InputMaybe<Array<TorrentFilesOrderByInput>>;
  page?: InputMaybe<Scalars['Int']['input']>;
  totalCount?: InputMaybe<Scalars['Boolean']['input']>;
};

export type TorrentFilesQueryResult = {
  __typename?: 'TorrentFilesQueryResult';
  hasNextPage?: Maybe<Scalars['Boolean']['output']>;
  items: Array<TorrentFile>;
  totalCount: Scalars['Int']['output'];
};

export type TorrentListSourcesResult = {
  __typename?: 'TorrentListSourcesResult';
  sources: Array<TorrentSource>;
};

export type TorrentMetricsBucket = {
  __typename?: 'TorrentMetricsBucket';
  bucket: Scalars['DateTime']['output'];
  count: Scalars['Int']['output'];
  source: Scalars['String']['output'];
  updated: Scalars['Boolean']['output'];
};

export type TorrentMetricsQueryInput = {
  bucketDuration: MetricsBucketDuration;
  endTime?: InputMaybe<Scalars['DateTime']['input']>;
  sources?: InputMaybe<Array<Scalars['String']['input']>>;
  startTime?: InputMaybe<Scalars['DateTime']['input']>;
};

export type TorrentMetricsQueryResult = {
  __typename?: 'TorrentMetricsQueryResult';
  buckets: Array<TorrentMetricsBucket>;
};

export type TorrentMutation = {
  __typename?: 'TorrentMutation';
  delete?: Maybe<Scalars['Void']['output']>;
  deleteBySearch: TorrentBulkActionResult;
  deleteTags?: Maybe<Scalars['Void']['output']>;
  deleteTagsBySearch: TorrentBulkActionResult;
  putTags?: Maybe<Scalars['Void']['output']>;
  putTagsBySearch: TorrentBulkActionResult;
  refreshPeers: TorrentPeersRefreshResult;
  reprocess?: Maybe<Scalars['Void']['output']>;
  reprocessBySearch: TorrentBulkActionResult;
  setTags?: Maybe<Scalars['Void']['output']>;
  setTagsBySearch: TorrentBulkActionResult;
};


export type TorrentMutationDeleteArgs = {
  infoHashes: Array<Scalars['Hash20']['input']>;
};


export type TorrentMutationDeleteBySearchArgs = {
  search: TorrentContentSearchQueryInput;
};


export type TorrentMutationDeleteTagsArgs = {
  infoHashes?: InputMaybe<Array<Scalars['Hash20']['input']>>;
  tagNames?: InputMaybe<Array<Scalars['String']['input']>>;
};


export type TorrentMutationDeleteTagsBySearchArgs = {
  search: TorrentContentSearchQueryInput;
  tagNames: Array<Scalars['String']['input']>;
};


export type TorrentMutationPutTagsArgs = {
  infoHashes: Array<Scalars['Hash20']['input']>;
  tagNames: Array<Scalars['String']['input']>;
};


export type TorrentMutationPutTagsBySearchArgs = {
  search: TorrentContentSearchQueryInput;
  tagNames: Array<Scalars['String']['input']>;
};


export type TorrentMutationRefreshPeersArgs = {
  infoHashes: Array<Scalars['Hash20']['input']>;
};


export type TorrentMutationReprocessArgs = {
  input: TorrentReprocessInput;
};


export type TorrentMutationReprocessBySearchArgs = {
  input: TorrentReprocessBySearchInput;
};


export type TorrentMutationSetTagsArgs = {
  infoHashes: Array<Scalars['Hash20']['input']>;
  tagNames: Array<Scalars['String']['input']>;
};


export type TorrentMutationSetTagsBySearchArgs = {
  search: TorrentContentSearchQueryInput;
  tagNames: Array<Scalars['String']['input']>;
};

export type TorrentPeersRefreshItem = {
  __typename?: 'TorrentPeersRefreshItem';
  error?: Maybe<Scalars['String']['output']>;
  infoHash: Scalars['Hash20']['output'];
  leechers?: Maybe<Scalars['Int']['output']>;
  peersUpdatedAt?: Maybe<Scalars['DateTime']['output']>;
  seeders?: Maybe<Scalars['Int']['output']>;
};

export type TorrentPeersRefreshResult = {
  __typename?: 'TorrentPeersRefreshResult';
  items: Array<TorrentPeersRefreshItem>;
};

export type TorrentQuery = {
  __typename?: 'TorrentQuery';
  files: TorrentFilesQueryResult;
  listSources: TorrentListSourcesResult;
  metrics: TorrentMetricsQueryResult;
  suggestTags: TorrentSuggestTagsResult;
};


export type TorrentQueryFilesArgs = {
  input: TorrentFilesQueryInput;
};


export type TorrentQueryMetricsArgs = {
  input: TorrentMetricsQueryInput;
};


export type TorrentQuerySuggestTagsArgs = {
  input?: InputMaybe<SuggestTagsQueryInput>;
};

export type TorrentReprocessBySearchInput = {
  apisDisabled?: InputMaybe<Scalars['Boolean']['input']>;
  classifierRematch?: InputMaybe<Scalars['Boolean']['input']>;
  classifierWorkflow?: InputMaybe<Scalars['String']['input']>;
  localSearchDisabled?: InputMaybe<Scalars['Boolean']['input']>;
  search: TorrentContentSearchQueryInput;
};

export type TorrentReprocessInput = {
  apisDisabled?: InputMaybe<Scalars['Boolean']['input']>;
  classifierRematch?: InputMaybe<Scalars['Boolean']['input']>;
  classifierWorkflow?: InputMaybe<Scalars['String']['input']>;
  infoHashes: Array<Scalars['Hash20']['input']>;
  localSearchDisabled?: InputMaybe<Scalars['Boolean']['input']>;
};

export type TorrentSource = {
  __typename?: 'TorrentSource';
  key: Scalars['String']['output'];
  name: Scalars['String']['output'];
};

export type TorrentSourceAgg = {
  __typename?: 'TorrentSourceAgg';
  count: Scalars['Int']['output'];
  isEstimate: Scalars['Boolean']['output'];
  label: Scalars['String']['output'];
  value: Scalars['String']['output'];
};

export type TorrentSourceFacetInput = {
  aggregate?: InputMaybe<Scalars['Boolean']['input']>;
  filter?: InputMaybe<Array<Scalars['String']['input']>>;
  logic?: InputMaybe<FacetLogic>;
};

export type TorrentSourceInfo = {
  __typename?: 'TorrentSourceInfo';
  importId?: Maybe<Scalars['String']['output']>;
  key: Scalars['String']['output'];
  leechers?: Maybe<Scalars['Int']['output']>;
  name: Scalars['String']['output'];
  seeders?: Maybe<Scalars['Int']['output']>;
};

export type TorrentSuggestTagsResult = {
  __typename?: 'TorrentSuggestTagsResult';
  suggestions: Array<SuggestedTag>;
};

export type TorrentTagAgg = {
  __typename?: 'TorrentTagAgg';
  count: Scalars['Int']['output'];
  isEstimate: Scalars['Boolean']['output'];
  label: Scalars['String']['output'];
  value: Scalars['String']['output'];
};

export type TorrentTagFacetInput = {
  aggregate?: InputMaybe<Scalars['Boolean']['input']>;
  filter?: InputMaybe<Array<Scalars['String']['input']>>;
  logic?: InputMaybe<FacetLogic>;
};

export type Video3D =
  | 'V3D'
  | 'V3DOU'
  | 'V3DSBS';

export type VideoCodec =
  | 'AV1'
  | 'DivX'
  | 'H264'
  | 'MPEG2'
  | 'MPEG4'
  | 'XviD'
  | 'x264'
  | 'x265';

export type VideoModifier =
  | 'BRDISK'
  | 'RAWHD'
  | 'REGIONAL'
  | 'REMUX'
  | 'SCREENER';

export type VideoResolution =
  | 'V360p'
  | 'V480p'
  | 'V540p'
  | 'V576p'
  | 'V720p'
  | 'V1080p'
  | 'V1440p'
  | 'V2160p'
  | 'V4320p';

export type VideoResolutionAgg = {
  __typename?: 'VideoResolutionAgg';
  count: Scalars['Int']['output'];
  isEstimate: Scalars['Boolean']['output'];
  label: Scalars['String']['output'];
  value?: Maybe<VideoResolution>;
};

export type VideoResolutionFacetInput = {
  aggregate?: InputMaybe<Scalars['Boolean']['input']>;
  filter?: InputMaybe<Array<InputMaybe<VideoResolution>>>;
};

export type VideoSource =
  | 'BluRay'
  | 'CAM'
  | 'DVD'
  | 'TELECINE'
  | 'TELESYNC'
  | 'TV'
  | 'WEBDL'
  | 'WEBRip'
  | 'WORKPRINT';

export type VideoSourceAgg = {
  __typename?: 'VideoSourceAgg';
  count: Scalars['Int']['output'];
  isEstimate: Scalars['Boolean']['output'];
  label: Scalars['String']['output'];
  value?: Maybe<VideoSource>;
};

export type VideoSourceFacetInput = {
  aggregate?: InputMaybe<Scalars['Boolean']['input']>;
  filter?: InputMaybe<Array<InputMaybe<VideoSource>>>;
};

export type Worker = {
  __typename?: 'Worker';
  key: Scalars['String']['output'];
  started: Scalars['Boolean']['output'];
};

export type WorkersListAllQueryResult = {
  __typename?: 'WorkersListAllQueryResult';
  workers: Array<Worker>;
};

export type WorkersQuery = {
  __typename?: 'WorkersQuery';
  listAll: WorkersListAllQueryResult;
};

export type AuthUserFieldsFragment = { __typename?: 'AuthUser', id: string, username: string, role: AuthRole, enabled: boolean, createdAt: string, updatedAt: string };

export type AuthApiKeyFieldsFragment = { __typename?: 'AuthAPIKey', id: string, userId: string, username: string, name: string, keyPrefix: string, role: AuthRole, lastUsedAt?: string | null, expiresAt?: string | null, createdAt: string };

export type ContentFragment = { __typename?: 'Content', type: ContentType, source: string, id: string, title: string, releaseDate?: string | null, releaseYear?: number | null, overview?: string | null, runtime?: number | null, voteAverage?: number | null, voteCount?: number | null, createdAt: string, updatedAt: string, metadataSource: { __typename?: 'MetadataSource', key: string, name: string }, originalLanguage?: { __typename?: 'LanguageInfo', id: string, name: string } | null, attributes: Array<{ __typename?: 'ContentAttribute', source: string, key: string, value: string, createdAt: string, updatedAt: string, metadataSource: { __typename?: 'MetadataSource', key: string, name: string } }>, collections: Array<{ __typename?: 'ContentCollection', type: string, source: string, id: string, name: string, createdAt: string, updatedAt: string, metadataSource: { __typename?: 'MetadataSource', key: string, name: string } }>, externalLinks: Array<{ __typename?: 'ExternalLink', url: string, metadataSource: { __typename?: 'MetadataSource', key: string, name: string } }> };

export type QueueJobFragment = { __typename?: 'QueueJob', id: string, queue: string, status: QueueJobStatus, payload: string, priority: number, retries: number, maxRetries: number, runAfter: string, ranAt?: string | null, error?: string | null, createdAt: string };

export type QueueJobsQueryResultFragment = { __typename?: 'QueueJobsQueryResult', totalCount: number, hasNextPage?: boolean | null, items: Array<{ __typename?: 'QueueJob', id: string, queue: string, status: QueueJobStatus, payload: string, priority: number, retries: number, maxRetries: number, runAfter: string, ranAt?: string | null, error?: string | null, createdAt: string }>, aggregations: { __typename?: 'QueueJobsAggregations', queue?: Array<{ __typename?: 'QueueJobQueueAgg', value: string, label: string, count: number }> | null, status?: Array<{ __typename?: 'QueueJobStatusAgg', value: QueueJobStatus, label: string, count: number }> | null } };

export type RssFeedFieldsFragment = { __typename?: 'RssFeed', id: string, name: string, url: string, sourceKey: string, enabled: boolean, pollIntervalSeconds: number, fetchMetadata: boolean, defaultContentType?: string | null, defaultTags: Array<string>, headerKeys: Array<string>, hasHeaders: boolean, lastPolledAt?: string | null, lastError?: string | null, lastItemCount: number, totalImported: number, createdAt: string, updatedAt: string };

export type SavedSearchFieldsFragment = { __typename?: 'SavedSearch', id: string, name: string, slug: string, feedEnabled: boolean, feedLimit: number, createdAt: string, updatedAt: string, queryParams: { __typename?: 'SavedSearchParams', queryString?: string | null, searchScope?: TorrentContentSearchScope | null, partialMatch?: boolean | null, contentType?: string | null, sizeRange?: { __typename?: 'SavedSearchIntRange', min?: number | null, max?: number | null } | null, seedersRange?: { __typename?: 'SavedSearchIntRange', min?: number | null, max?: number | null } | null, publishedRange?: { __typename?: 'SavedSearchPublishedRange', preset?: string | null, from?: string | null, to?: string | null } | null, facets: { __typename?: 'SavedSearchFacets', genre?: Array<string> | null, language?: Array<string> | null, fileType?: Array<string> | null, torrentSource?: Array<string> | null, torrentTag?: Array<string> | null, videoResolution?: Array<string> | null, videoSource?: Array<string> | null }, orderBy?: { __typename?: 'SavedSearchOrderBy', field: TorrentContentOrderByField, descending: boolean } | null } };

export type TorrentFragment = { __typename?: 'Torrent', infoHash: string, name: string, size: number, filesStatus: FilesStatus, filesCount?: number | null, hasFilesInfo: boolean, singleFile?: boolean | null, fileType?: FileType | null, seeders?: number | null, leechers?: number | null, tagNames: Array<string>, magnetUri: string, createdAt: string, updatedAt: string, sources: Array<{ __typename?: 'TorrentSourceInfo', key: string, name: string }> };

export type TorrentContentFragment = { __typename?: 'TorrentContent', id: string, infoHash: string, contentType?: ContentType | null, title: string, video3d?: Video3D | null, videoCodec?: VideoCodec | null, videoModifier?: VideoModifier | null, videoResolution?: VideoResolution | null, videoSource?: VideoSource | null, seeders?: number | null, leechers?: number | null, peersUpdatedAt?: string | null, publishedAt: string, createdAt: string, updatedAt: string, matchedFilesCount: number, torrent: { __typename?: 'Torrent', infoHash: string, name: string, size: number, filesStatus: FilesStatus, filesCount?: number | null, hasFilesInfo: boolean, singleFile?: boolean | null, fileType?: FileType | null, seeders?: number | null, leechers?: number | null, tagNames: Array<string>, magnetUri: string, createdAt: string, updatedAt: string, sources: Array<{ __typename?: 'TorrentSourceInfo', key: string, name: string }> }, content?: { __typename?: 'Content', type: ContentType, source: string, id: string, title: string, releaseDate?: string | null, releaseYear?: number | null, overview?: string | null, runtime?: number | null, voteAverage?: number | null, voteCount?: number | null, createdAt: string, updatedAt: string, metadataSource: { __typename?: 'MetadataSource', key: string, name: string }, originalLanguage?: { __typename?: 'LanguageInfo', id: string, name: string } | null, attributes: Array<{ __typename?: 'ContentAttribute', source: string, key: string, value: string, createdAt: string, updatedAt: string, metadataSource: { __typename?: 'MetadataSource', key: string, name: string } }>, collections: Array<{ __typename?: 'ContentCollection', type: string, source: string, id: string, name: string, createdAt: string, updatedAt: string, metadataSource: { __typename?: 'MetadataSource', key: string, name: string } }>, externalLinks: Array<{ __typename?: 'ExternalLink', url: string, metadataSource: { __typename?: 'MetadataSource', key: string, name: string } }> } | null, languages?: Array<{ __typename?: 'LanguageInfo', id: string, name: string }> | null, episodes?: { __typename?: 'Episodes', label: string, seasons: Array<{ __typename?: 'Season', season: number, episodes?: Array<number> | null }> } | null, matchedFiles?: Array<{ __typename?: 'TorrentFile', infoHash: string, index: number, path: string, size: number, fileType?: FileType | null, createdAt: string, updatedAt: string }> | null };

export type TorrentContentSearchResultFragment = { __typename?: 'TorrentContentSearchResult', totalCount: number, totalCountIsEstimate: boolean, hasNextPage?: boolean | null, items: Array<{ __typename?: 'TorrentContent', id: string, infoHash: string, contentType?: ContentType | null, title: string, video3d?: Video3D | null, videoCodec?: VideoCodec | null, videoModifier?: VideoModifier | null, videoResolution?: VideoResolution | null, videoSource?: VideoSource | null, seeders?: number | null, leechers?: number | null, peersUpdatedAt?: string | null, publishedAt: string, createdAt: string, updatedAt: string, matchedFilesCount: number, torrent: { __typename?: 'Torrent', infoHash: string, name: string, size: number, filesStatus: FilesStatus, filesCount?: number | null, hasFilesInfo: boolean, singleFile?: boolean | null, fileType?: FileType | null, seeders?: number | null, leechers?: number | null, tagNames: Array<string>, magnetUri: string, createdAt: string, updatedAt: string, sources: Array<{ __typename?: 'TorrentSourceInfo', key: string, name: string }> }, content?: { __typename?: 'Content', type: ContentType, source: string, id: string, title: string, releaseDate?: string | null, releaseYear?: number | null, overview?: string | null, runtime?: number | null, voteAverage?: number | null, voteCount?: number | null, createdAt: string, updatedAt: string, metadataSource: { __typename?: 'MetadataSource', key: string, name: string }, originalLanguage?: { __typename?: 'LanguageInfo', id: string, name: string } | null, attributes: Array<{ __typename?: 'ContentAttribute', source: string, key: string, value: string, createdAt: string, updatedAt: string, metadataSource: { __typename?: 'MetadataSource', key: string, name: string } }>, collections: Array<{ __typename?: 'ContentCollection', type: string, source: string, id: string, name: string, createdAt: string, updatedAt: string, metadataSource: { __typename?: 'MetadataSource', key: string, name: string } }>, externalLinks: Array<{ __typename?: 'ExternalLink', url: string, metadataSource: { __typename?: 'MetadataSource', key: string, name: string } }> } | null, languages?: Array<{ __typename?: 'LanguageInfo', id: string, name: string }> | null, episodes?: { __typename?: 'Episodes', label: string, seasons: Array<{ __typename?: 'Season', season: number, episodes?: Array<number> | null }> } | null, matchedFiles?: Array<{ __typename?: 'TorrentFile', infoHash: string, index: number, path: string, size: number, fileType?: FileType | null, createdAt: string, updatedAt: string }> | null }>, aggregations: { __typename?: 'TorrentContentAggregations', contentType?: Array<{ __typename?: 'ContentTypeAgg', value?: ContentType | null, label: string, count: number, isEstimate: boolean }> | null, torrentSource?: Array<{ __typename?: 'TorrentSourceAgg', value: string, label: string, count: number, isEstimate: boolean }> | null, torrentTag?: Array<{ __typename?: 'TorrentTagAgg', value: string, label: string, count: number, isEstimate: boolean }> | null, torrentFileType?: Array<{ __typename?: 'TorrentFileTypeAgg', value: FileType, label: string, count: number, isEstimate: boolean }> | null, language?: Array<{ __typename?: 'LanguageAgg', value: Language, label: string, count: number, isEstimate: boolean }> | null, genre?: Array<{ __typename?: 'GenreAgg', value: string, label: string, count: number, isEstimate: boolean }> | null, releaseYear?: Array<{ __typename?: 'ReleaseYearAgg', value?: number | null, label: string, count: number, isEstimate: boolean }> | null, videoResolution?: Array<{ __typename?: 'VideoResolutionAgg', value?: VideoResolution | null, label: string, count: number, isEstimate: boolean }> | null, videoSource?: Array<{ __typename?: 'VideoSourceAgg', value?: VideoSource | null, label: string, count: number, isEstimate: boolean }> | null } };

export type TorrentFileFragment = { __typename?: 'TorrentFile', infoHash: string, index: number, path: string, size: number, fileType?: FileType | null, createdAt: string, updatedAt: string };

export type TorrentFilesQueryResultFragment = { __typename?: 'TorrentFilesQueryResult', totalCount: number, hasNextPage?: boolean | null, items: Array<{ __typename?: 'TorrentFile', infoHash: string, index: number, path: string, size: number, fileType?: FileType | null, createdAt: string, updatedAt: string }> };

export type AuthChangePasswordMutationVariables = Exact<{
  currentPassword: Scalars['String']['input'];
  newPassword: Scalars['String']['input'];
}>;


export type AuthChangePasswordMutation = { __typename?: 'Mutation', auth: { __typename?: 'AuthMutation', changePassword?: void | null } };

export type AuthCreateApiKeyMutationVariables = Exact<{
  input: AuthCreateApiKeyInput;
}>;


export type AuthCreateApiKeyMutation = { __typename?: 'Mutation', auth: { __typename?: 'AuthMutation', createAPIKey: { __typename?: 'AuthCreateAPIKeyResult', token: string, apiKey: { __typename?: 'AuthAPIKey', id: string, userId: string, username: string, name: string, keyPrefix: string, role: AuthRole, lastUsedAt?: string | null, expiresAt?: string | null, createdAt: string } } } };

export type AuthCreateUserMutationVariables = Exact<{
  input: AuthCreateUserInput;
}>;


export type AuthCreateUserMutation = { __typename?: 'Mutation', auth: { __typename?: 'AuthMutation', createUser: { __typename?: 'AuthUser', id: string, username: string, role: AuthRole, enabled: boolean, createdAt: string, updatedAt: string } } };

export type AuthDeleteApiKeyMutationVariables = Exact<{
  id: Scalars['ID']['input'];
}>;


export type AuthDeleteApiKeyMutation = { __typename?: 'Mutation', auth: { __typename?: 'AuthMutation', deleteAPIKey?: void | null } };

export type AuthDeleteUserMutationVariables = Exact<{
  id: Scalars['ID']['input'];
}>;


export type AuthDeleteUserMutation = { __typename?: 'Mutation', auth: { __typename?: 'AuthMutation', deleteUser?: void | null } };

export type AuthLoginMutationVariables = Exact<{
  username: Scalars['String']['input'];
  password: Scalars['String']['input'];
}>;


export type AuthLoginMutation = { __typename?: 'Mutation', auth: { __typename?: 'AuthMutation', login: { __typename?: 'AuthLoginResult', token: string, user: { __typename?: 'AuthUser', id: string, username: string, role: AuthRole, enabled: boolean, createdAt: string, updatedAt: string } } } };

export type AuthSetupInitialAdminMutationVariables = Exact<{
  username: Scalars['String']['input'];
  password: Scalars['String']['input'];
}>;


export type AuthSetupInitialAdminMutation = { __typename?: 'Mutation', auth: { __typename?: 'AuthMutation', setupInitialAdmin: { __typename?: 'AuthLoginResult', token: string, user: { __typename?: 'AuthUser', id: string, username: string, role: AuthRole, enabled: boolean, createdAt: string, updatedAt: string } } } };

export type AuthUpdateUserMutationVariables = Exact<{
  input: AuthUpdateUserInput;
}>;


export type AuthUpdateUserMutation = { __typename?: 'Mutation', auth: { __typename?: 'AuthMutation', updateUser: { __typename?: 'AuthUser', id: string, username: string, role: AuthRole, enabled: boolean, createdAt: string, updatedAt: string } } };

export type BittorrentSendTorrentsMutationVariables = Exact<{
  input: BittorrentSendInput;
}>;


export type BittorrentSendTorrentsMutation = { __typename?: 'Mutation', bittorrent: { __typename?: 'BittorrentMutation', sendTorrents: { __typename?: 'BittorrentSendResult', client: string, sent: number, failed: number, items: Array<{ __typename?: 'BittorrentSendItemResult', infoHash: string, ok: boolean, error?: string | null }> } } };

export type BittorrentTestClientMutationVariables = Exact<{
  clientId: Scalars['String']['input'];
}>;


export type BittorrentTestClientMutation = { __typename?: 'Mutation', bittorrent: { __typename?: 'BittorrentMutation', testClient: { __typename?: 'BittorrentTestResult', ok: boolean, version: string, error?: string | null } } };

export type ProwlarrSyncNowMutationVariables = Exact<{
  indexerId?: InputMaybe<Scalars['Int']['input']>;
}>;


export type ProwlarrSyncNowMutation = { __typename?: 'Mutation', prowlarr: { __typename?: 'ProwlarrMutation', syncNow: { __typename?: 'ProwlarrSyncResult', started: boolean, alreadyRunning: boolean, indexersSynced: number, indexersFailed: number, itemsFound: number, imported: number, failed: number, errors: Array<string> } } };

export type QueueEnqueueReprocessTorrentsBatchMutationVariables = Exact<{
  input: QueueEnqueueReprocessTorrentsBatchInput;
}>;


export type QueueEnqueueReprocessTorrentsBatchMutation = { __typename?: 'Mutation', queue: { __typename?: 'QueueMutation', enqueueReprocessTorrentsBatch?: void | null } };

export type QueuePurgeJobsMutationVariables = Exact<{
  input: QueuePurgeJobsInput;
}>;


export type QueuePurgeJobsMutation = { __typename?: 'Mutation', queue: { __typename?: 'QueueMutation', purgeJobs?: void | null } };

export type RssFeedCreateMutationVariables = Exact<{
  input: RssFeedCreateInput;
}>;


export type RssFeedCreateMutation = { __typename?: 'Mutation', rssFeed: { __typename?: 'RssFeedMutation', create: { __typename?: 'RssFeed', id: string, name: string, url: string, sourceKey: string, enabled: boolean, pollIntervalSeconds: number, fetchMetadata: boolean, defaultContentType?: string | null, defaultTags: Array<string>, headerKeys: Array<string>, hasHeaders: boolean, lastPolledAt?: string | null, lastError?: string | null, lastItemCount: number, totalImported: number, createdAt: string, updatedAt: string } } };

export type RssFeedDeleteMutationVariables = Exact<{
  id: Scalars['ID']['input'];
}>;


export type RssFeedDeleteMutation = { __typename?: 'Mutation', rssFeed: { __typename?: 'RssFeedMutation', delete?: void | null } };

export type RssFeedPollNowMutationVariables = Exact<{
  id: Scalars['ID']['input'];
}>;


export type RssFeedPollNowMutation = { __typename?: 'Mutation', rssFeed: { __typename?: 'RssFeedMutation', pollNow: { __typename?: 'RssFeedPollResult', itemsFound: number, imported: number, failed: number, metadataPending: number, error?: string | null, feed: { __typename?: 'RssFeed', id: string, name: string, url: string, sourceKey: string, enabled: boolean, pollIntervalSeconds: number, fetchMetadata: boolean, defaultContentType?: string | null, defaultTags: Array<string>, headerKeys: Array<string>, hasHeaders: boolean, lastPolledAt?: string | null, lastError?: string | null, lastItemCount: number, totalImported: number, createdAt: string, updatedAt: string } } } };

export type RssFeedTestUrlMutationVariables = Exact<{
  input: RssFeedTestUrlInput;
}>;


export type RssFeedTestUrlMutation = { __typename?: 'Mutation', rssFeed: { __typename?: 'RssFeedMutation', testUrl: { __typename?: 'RssFeedTestResult', ok: boolean, itemsFound: number, sampleTitles: Array<string>, error?: string | null } } };

export type RssFeedUpdateMutationVariables = Exact<{
  input: RssFeedUpdateInput;
}>;


export type RssFeedUpdateMutation = { __typename?: 'Mutation', rssFeed: { __typename?: 'RssFeedMutation', update: { __typename?: 'RssFeed', id: string, name: string, url: string, sourceKey: string, enabled: boolean, pollIntervalSeconds: number, fetchMetadata: boolean, defaultContentType?: string | null, defaultTags: Array<string>, headerKeys: Array<string>, hasHeaders: boolean, lastPolledAt?: string | null, lastError?: string | null, lastItemCount: number, totalImported: number, createdAt: string, updatedAt: string } } };

export type SavedSearchCreateMutationVariables = Exact<{
  input: SavedSearchCreateInput;
}>;


export type SavedSearchCreateMutation = { __typename?: 'Mutation', savedSearch: { __typename?: 'SavedSearchMutation', create: { __typename?: 'SavedSearch', id: string, name: string, slug: string, feedEnabled: boolean, feedLimit: number, createdAt: string, updatedAt: string, queryParams: { __typename?: 'SavedSearchParams', queryString?: string | null, searchScope?: TorrentContentSearchScope | null, partialMatch?: boolean | null, contentType?: string | null, sizeRange?: { __typename?: 'SavedSearchIntRange', min?: number | null, max?: number | null } | null, seedersRange?: { __typename?: 'SavedSearchIntRange', min?: number | null, max?: number | null } | null, publishedRange?: { __typename?: 'SavedSearchPublishedRange', preset?: string | null, from?: string | null, to?: string | null } | null, facets: { __typename?: 'SavedSearchFacets', genre?: Array<string> | null, language?: Array<string> | null, fileType?: Array<string> | null, torrentSource?: Array<string> | null, torrentTag?: Array<string> | null, videoResolution?: Array<string> | null, videoSource?: Array<string> | null }, orderBy?: { __typename?: 'SavedSearchOrderBy', field: TorrentContentOrderByField, descending: boolean } | null } } } };

export type SavedSearchDeleteMutationVariables = Exact<{
  id: Scalars['ID']['input'];
}>;


export type SavedSearchDeleteMutation = { __typename?: 'Mutation', savedSearch: { __typename?: 'SavedSearchMutation', delete?: void | null } };

export type SavedSearchUpdateMutationVariables = Exact<{
  input: SavedSearchUpdateInput;
}>;


export type SavedSearchUpdateMutation = { __typename?: 'Mutation', savedSearch: { __typename?: 'SavedSearchMutation', update: { __typename?: 'SavedSearch', id: string, name: string, slug: string, feedEnabled: boolean, feedLimit: number, createdAt: string, updatedAt: string, queryParams: { __typename?: 'SavedSearchParams', queryString?: string | null, searchScope?: TorrentContentSearchScope | null, partialMatch?: boolean | null, contentType?: string | null, sizeRange?: { __typename?: 'SavedSearchIntRange', min?: number | null, max?: number | null } | null, seedersRange?: { __typename?: 'SavedSearchIntRange', min?: number | null, max?: number | null } | null, publishedRange?: { __typename?: 'SavedSearchPublishedRange', preset?: string | null, from?: string | null, to?: string | null } | null, facets: { __typename?: 'SavedSearchFacets', genre?: Array<string> | null, language?: Array<string> | null, fileType?: Array<string> | null, torrentSource?: Array<string> | null, torrentTag?: Array<string> | null, videoResolution?: Array<string> | null, videoSource?: Array<string> | null }, orderBy?: { __typename?: 'SavedSearchOrderBy', field: TorrentContentOrderByField, descending: boolean } | null } } } };

export type TorrentDeleteMutationVariables = Exact<{
  infoHashes: Array<Scalars['Hash20']['input']> | Scalars['Hash20']['input'];
}>;


export type TorrentDeleteMutation = { __typename?: 'Mutation', torrent: { __typename?: 'TorrentMutation', delete?: void | null } };

export type TorrentDeleteBySearchMutationVariables = Exact<{
  search: TorrentContentSearchQueryInput;
}>;


export type TorrentDeleteBySearchMutation = { __typename?: 'Mutation', torrent: { __typename?: 'TorrentMutation', deleteBySearch: { __typename?: 'TorrentBulkActionResult', affectedCount: number } } };

export type TorrentDeleteTagsMutationVariables = Exact<{
  infoHashes?: InputMaybe<Array<Scalars['Hash20']['input']> | Scalars['Hash20']['input']>;
  tagNames?: InputMaybe<Array<Scalars['String']['input']> | Scalars['String']['input']>;
}>;


export type TorrentDeleteTagsMutation = { __typename?: 'Mutation', torrent: { __typename?: 'TorrentMutation', deleteTags?: void | null } };

export type TorrentDeleteTagsBySearchMutationVariables = Exact<{
  search: TorrentContentSearchQueryInput;
  tagNames: Array<Scalars['String']['input']> | Scalars['String']['input'];
}>;


export type TorrentDeleteTagsBySearchMutation = { __typename?: 'Mutation', torrent: { __typename?: 'TorrentMutation', deleteTagsBySearch: { __typename?: 'TorrentBulkActionResult', affectedCount: number } } };

export type TorrentPutTagsMutationVariables = Exact<{
  infoHashes: Array<Scalars['Hash20']['input']> | Scalars['Hash20']['input'];
  tagNames: Array<Scalars['String']['input']> | Scalars['String']['input'];
}>;


export type TorrentPutTagsMutation = { __typename?: 'Mutation', torrent: { __typename?: 'TorrentMutation', putTags?: void | null } };

export type TorrentPutTagsBySearchMutationVariables = Exact<{
  search: TorrentContentSearchQueryInput;
  tagNames: Array<Scalars['String']['input']> | Scalars['String']['input'];
}>;


export type TorrentPutTagsBySearchMutation = { __typename?: 'Mutation', torrent: { __typename?: 'TorrentMutation', putTagsBySearch: { __typename?: 'TorrentBulkActionResult', affectedCount: number } } };

export type TorrentRefreshPeersMutationVariables = Exact<{
  infoHashes: Array<Scalars['Hash20']['input']> | Scalars['Hash20']['input'];
}>;


export type TorrentRefreshPeersMutation = { __typename?: 'Mutation', torrent: { __typename?: 'TorrentMutation', refreshPeers: { __typename?: 'TorrentPeersRefreshResult', items: Array<{ __typename?: 'TorrentPeersRefreshItem', infoHash: string, seeders?: number | null, leechers?: number | null, peersUpdatedAt?: string | null, error?: string | null }> } } };

export type TorrentReprocessMutationVariables = Exact<{
  input: TorrentReprocessInput;
}>;


export type TorrentReprocessMutation = { __typename?: 'Mutation', torrent: { __typename?: 'TorrentMutation', reprocess?: void | null } };

export type TorrentReprocessBySearchMutationVariables = Exact<{
  input: TorrentReprocessBySearchInput;
}>;


export type TorrentReprocessBySearchMutation = { __typename?: 'Mutation', torrent: { __typename?: 'TorrentMutation', reprocessBySearch: { __typename?: 'TorrentBulkActionResult', affectedCount: number } } };

export type TorrentSetTagsMutationVariables = Exact<{
  infoHashes: Array<Scalars['Hash20']['input']> | Scalars['Hash20']['input'];
  tagNames: Array<Scalars['String']['input']> | Scalars['String']['input'];
}>;


export type TorrentSetTagsMutation = { __typename?: 'Mutation', torrent: { __typename?: 'TorrentMutation', setTags?: void | null } };

export type TorrentSetTagsBySearchMutationVariables = Exact<{
  search: TorrentContentSearchQueryInput;
  tagNames: Array<Scalars['String']['input']> | Scalars['String']['input'];
}>;


export type TorrentSetTagsBySearchMutation = { __typename?: 'Mutation', torrent: { __typename?: 'TorrentMutation', setTagsBySearch: { __typename?: 'TorrentBulkActionResult', affectedCount: number } } };

export type AuthApiKeysQueryVariables = Exact<{
  allUsers?: InputMaybe<Scalars['Boolean']['input']>;
}>;


export type AuthApiKeysQuery = { __typename?: 'Query', auth: { __typename?: 'AuthQuery', apiKeys: Array<{ __typename?: 'AuthAPIKey', id: string, userId: string, username: string, name: string, keyPrefix: string, role: AuthRole, lastUsedAt?: string | null, expiresAt?: string | null, createdAt: string }> } };

export type AuthMeQueryVariables = Exact<{ [key: string]: never; }>;


export type AuthMeQuery = { __typename?: 'Query', auth: { __typename?: 'AuthQuery', me: { __typename?: 'AuthMe', authenticated: boolean, authMethod: string, role: string, username: string, user?: { __typename?: 'AuthUser', id: string, username: string, role: AuthRole, enabled: boolean, createdAt: string, updatedAt: string } | null } } };

export type AuthStatusQueryVariables = Exact<{ [key: string]: never; }>;


export type AuthStatusQuery = { __typename?: 'Query', auth: { __typename?: 'AuthQuery', status: { __typename?: 'AuthStatus', enabled: boolean, allowAnonymousRead: boolean, hasUsers: boolean, proxyEnabled: boolean } } };

export type AuthUsersQueryVariables = Exact<{ [key: string]: never; }>;


export type AuthUsersQuery = { __typename?: 'Query', auth: { __typename?: 'AuthQuery', users: Array<{ __typename?: 'AuthUser', id: string, username: string, role: AuthRole, enabled: boolean, createdAt: string, updatedAt: string }> } };

export type BittorrentClientsQueryVariables = Exact<{ [key: string]: never; }>;


export type BittorrentClientsQuery = { __typename?: 'Query', bittorrent: { __typename?: 'BittorrentQuery', clients: Array<{ __typename?: 'BittorrentClientInfo', id: string, name: string, enabled: boolean, configured: boolean, url: string, defaultCategory: string, defaultSavePath: string, defaultPaused: boolean }> } };

export type HealthCheckQueryVariables = Exact<{ [key: string]: never; }>;


export type HealthCheckQuery = { __typename?: 'Query', health: { __typename?: 'HealthQuery', status: HealthStatus, checks: Array<{ __typename?: 'HealthCheck', key: string, status: HealthStatus, timestamp: string, error?: string | null }> }, workers: { __typename?: 'WorkersQuery', listAll: { __typename?: 'WorkersListAllQueryResult', workers: Array<{ __typename?: 'Worker', key: string, started: boolean }> } } };

export type ProwlarrStatusQueryVariables = Exact<{ [key: string]: never; }>;


export type ProwlarrStatusQuery = { __typename?: 'Query', prowlarr: { __typename?: 'ProwlarrQuery', status: { __typename?: 'ProwlarrStatus', enabled: boolean, configured: boolean, url: string, pollIntervalSeconds: number, syncing: boolean, indexers: Array<{ __typename?: 'ProwlarrIndexerState', indexerId: number, name: string, slug: string, lastGuid?: string | null, lastPubDate?: string | null, lastSyncedAt?: string | null, lastError?: string | null, lastItemCount: number, totalImported: number, updatedAt: string }> } } };

export type QueueJobsQueryVariables = Exact<{
  input: QueueJobsQueryInput;
}>;


export type QueueJobsQuery = { __typename?: 'Query', queue: { __typename?: 'QueueQuery', jobs: { __typename?: 'QueueJobsQueryResult', totalCount: number, hasNextPage?: boolean | null, items: Array<{ __typename?: 'QueueJob', id: string, queue: string, status: QueueJobStatus, payload: string, priority: number, retries: number, maxRetries: number, runAfter: string, ranAt?: string | null, error?: string | null, createdAt: string }>, aggregations: { __typename?: 'QueueJobsAggregations', queue?: Array<{ __typename?: 'QueueJobQueueAgg', value: string, label: string, count: number }> | null, status?: Array<{ __typename?: 'QueueJobStatusAgg', value: QueueJobStatus, label: string, count: number }> | null } } } };

export type QueueMetricsQueryVariables = Exact<{
  input: QueueMetricsQueryInput;
}>;


export type QueueMetricsQuery = { __typename?: 'Query', queue: { __typename?: 'QueueQuery', metrics: { __typename?: 'QueueMetricsQueryResult', buckets: Array<{ __typename?: 'QueueMetricsBucket', queue: string, status: QueueJobStatus, createdAtBucket: string, ranAtBucket?: string | null, count: number, latency?: string | null }> } } };

export type RssFeedListQueryVariables = Exact<{ [key: string]: never; }>;


export type RssFeedListQuery = { __typename?: 'Query', rssFeed: { __typename?: 'RssFeedQuery', list: { __typename?: 'RssFeedListResult', items: Array<{ __typename?: 'RssFeed', id: string, name: string, url: string, sourceKey: string, enabled: boolean, pollIntervalSeconds: number, fetchMetadata: boolean, defaultContentType?: string | null, defaultTags: Array<string>, headerKeys: Array<string>, hasHeaders: boolean, lastPolledAt?: string | null, lastError?: string | null, lastItemCount: number, totalImported: number, createdAt: string, updatedAt: string }> } } };

export type SavedSearchListQueryVariables = Exact<{ [key: string]: never; }>;


export type SavedSearchListQuery = { __typename?: 'Query', savedSearch: { __typename?: 'SavedSearchQuery', list: { __typename?: 'SavedSearchListResult', items: Array<{ __typename?: 'SavedSearch', id: string, name: string, slug: string, feedEnabled: boolean, feedLimit: number, createdAt: string, updatedAt: string, queryParams: { __typename?: 'SavedSearchParams', queryString?: string | null, searchScope?: TorrentContentSearchScope | null, partialMatch?: boolean | null, contentType?: string | null, sizeRange?: { __typename?: 'SavedSearchIntRange', min?: number | null, max?: number | null } | null, seedersRange?: { __typename?: 'SavedSearchIntRange', min?: number | null, max?: number | null } | null, publishedRange?: { __typename?: 'SavedSearchPublishedRange', preset?: string | null, from?: string | null, to?: string | null } | null, facets: { __typename?: 'SavedSearchFacets', genre?: Array<string> | null, language?: Array<string> | null, fileType?: Array<string> | null, torrentSource?: Array<string> | null, torrentTag?: Array<string> | null, videoResolution?: Array<string> | null, videoSource?: Array<string> | null }, orderBy?: { __typename?: 'SavedSearchOrderBy', field: TorrentContentOrderByField, descending: boolean } | null } }> } } };

export type TorrentContentSearchQueryVariables = Exact<{
  input: TorrentContentSearchQueryInput;
}>;


export type TorrentContentSearchQuery = { __typename?: 'Query', torrentContent: { __typename?: 'TorrentContentQuery', search: { __typename?: 'TorrentContentSearchResult', totalCount: number, totalCountIsEstimate: boolean, hasNextPage?: boolean | null, items: Array<{ __typename?: 'TorrentContent', id: string, infoHash: string, contentType?: ContentType | null, title: string, video3d?: Video3D | null, videoCodec?: VideoCodec | null, videoModifier?: VideoModifier | null, videoResolution?: VideoResolution | null, videoSource?: VideoSource | null, seeders?: number | null, leechers?: number | null, peersUpdatedAt?: string | null, publishedAt: string, createdAt: string, updatedAt: string, matchedFilesCount: number, torrent: { __typename?: 'Torrent', infoHash: string, name: string, size: number, filesStatus: FilesStatus, filesCount?: number | null, hasFilesInfo: boolean, singleFile?: boolean | null, fileType?: FileType | null, seeders?: number | null, leechers?: number | null, tagNames: Array<string>, magnetUri: string, createdAt: string, updatedAt: string, sources: Array<{ __typename?: 'TorrentSourceInfo', key: string, name: string }> }, content?: { __typename?: 'Content', type: ContentType, source: string, id: string, title: string, releaseDate?: string | null, releaseYear?: number | null, overview?: string | null, runtime?: number | null, voteAverage?: number | null, voteCount?: number | null, createdAt: string, updatedAt: string, metadataSource: { __typename?: 'MetadataSource', key: string, name: string }, originalLanguage?: { __typename?: 'LanguageInfo', id: string, name: string } | null, attributes: Array<{ __typename?: 'ContentAttribute', source: string, key: string, value: string, createdAt: string, updatedAt: string, metadataSource: { __typename?: 'MetadataSource', key: string, name: string } }>, collections: Array<{ __typename?: 'ContentCollection', type: string, source: string, id: string, name: string, createdAt: string, updatedAt: string, metadataSource: { __typename?: 'MetadataSource', key: string, name: string } }>, externalLinks: Array<{ __typename?: 'ExternalLink', url: string, metadataSource: { __typename?: 'MetadataSource', key: string, name: string } }> } | null, languages?: Array<{ __typename?: 'LanguageInfo', id: string, name: string }> | null, episodes?: { __typename?: 'Episodes', label: string, seasons: Array<{ __typename?: 'Season', season: number, episodes?: Array<number> | null }> } | null, matchedFiles?: Array<{ __typename?: 'TorrentFile', infoHash: string, index: number, path: string, size: number, fileType?: FileType | null, createdAt: string, updatedAt: string }> | null }>, aggregations: { __typename?: 'TorrentContentAggregations', contentType?: Array<{ __typename?: 'ContentTypeAgg', value?: ContentType | null, label: string, count: number, isEstimate: boolean }> | null, torrentSource?: Array<{ __typename?: 'TorrentSourceAgg', value: string, label: string, count: number, isEstimate: boolean }> | null, torrentTag?: Array<{ __typename?: 'TorrentTagAgg', value: string, label: string, count: number, isEstimate: boolean }> | null, torrentFileType?: Array<{ __typename?: 'TorrentFileTypeAgg', value: FileType, label: string, count: number, isEstimate: boolean }> | null, language?: Array<{ __typename?: 'LanguageAgg', value: Language, label: string, count: number, isEstimate: boolean }> | null, genre?: Array<{ __typename?: 'GenreAgg', value: string, label: string, count: number, isEstimate: boolean }> | null, releaseYear?: Array<{ __typename?: 'ReleaseYearAgg', value?: number | null, label: string, count: number, isEstimate: boolean }> | null, videoResolution?: Array<{ __typename?: 'VideoResolutionAgg', value?: VideoResolution | null, label: string, count: number, isEstimate: boolean }> | null, videoSource?: Array<{ __typename?: 'VideoSourceAgg', value?: VideoSource | null, label: string, count: number, isEstimate: boolean }> | null } } } };

export type TorrentFilesQueryVariables = Exact<{
  input: TorrentFilesQueryInput;
}>;


export type TorrentFilesQuery = { __typename?: 'Query', torrent: { __typename?: 'TorrentQuery', files: { __typename?: 'TorrentFilesQueryResult', totalCount: number, hasNextPage?: boolean | null, items: Array<{ __typename?: 'TorrentFile', infoHash: string, index: number, path: string, size: number, fileType?: FileType | null, createdAt: string, updatedAt: string }> } } };

export type TorrentMetricsQueryVariables = Exact<{
  input: TorrentMetricsQueryInput;
}>;


export type TorrentMetricsQuery = { __typename?: 'Query', torrent: { __typename?: 'TorrentQuery', metrics: { __typename?: 'TorrentMetricsQueryResult', buckets: Array<{ __typename?: 'TorrentMetricsBucket', source: string, updated: boolean, bucket: string, count: number }> }, listSources: { __typename?: 'TorrentListSourcesResult', sources: Array<{ __typename?: 'TorrentSource', key: string, name: string }> } } };

export type TorrentSuggestTagsQueryVariables = Exact<{
  input: SuggestTagsQueryInput;
}>;


export type TorrentSuggestTagsQuery = { __typename?: 'Query', torrent: { __typename?: 'TorrentQuery', suggestTags: { __typename?: 'TorrentSuggestTagsResult', suggestions: Array<{ __typename?: 'SuggestedTag', name: string, count: number }> } } };

export type VersionQueryVariables = Exact<{ [key: string]: never; }>;


export type VersionQuery = { __typename?: 'Query', version: string };

export const AuthUserFieldsFragmentDoc = gql`
    fragment AuthUserFields on AuthUser {
  id
  username
  role
  enabled
  createdAt
  updatedAt
}
    `;
export const AuthApiKeyFieldsFragmentDoc = gql`
    fragment AuthAPIKeyFields on AuthAPIKey {
  id
  userId
  username
  name
  keyPrefix
  role
  lastUsedAt
  expiresAt
  createdAt
}
    `;
export const QueueJobFragmentDoc = gql`
    fragment QueueJob on QueueJob {
  id
  queue
  status
  payload
  priority
  retries
  maxRetries
  runAfter
  ranAt
  error
  createdAt
}
    `;
export const QueueJobsQueryResultFragmentDoc = gql`
    fragment QueueJobsQueryResult on QueueJobsQueryResult {
  items {
    ...QueueJob
  }
  totalCount
  hasNextPage
  aggregations {
    queue {
      value
      label
      count
    }
    status {
      value
      label
      count
    }
  }
}
    ${QueueJobFragmentDoc}`;
export const RssFeedFieldsFragmentDoc = gql`
    fragment RssFeedFields on RssFeed {
  id
  name
  url
  sourceKey
  enabled
  pollIntervalSeconds
  fetchMetadata
  defaultContentType
  defaultTags
  headerKeys
  hasHeaders
  lastPolledAt
  lastError
  lastItemCount
  totalImported
  createdAt
  updatedAt
}
    `;
export const SavedSearchFieldsFragmentDoc = gql`
    fragment SavedSearchFields on SavedSearch {
  id
  name
  slug
  feedEnabled
  feedLimit
  createdAt
  updatedAt
  queryParams {
    queryString
    searchScope
    partialMatch
    contentType
    sizeRange {
      min
      max
    }
    seedersRange {
      min
      max
    }
    publishedRange {
      preset
      from
      to
    }
    facets {
      genre
      language
      fileType
      torrentSource
      torrentTag
      videoResolution
      videoSource
    }
    orderBy {
      field
      descending
    }
  }
}
    `;
export const TorrentFragmentDoc = gql`
    fragment Torrent on Torrent {
  infoHash
  name
  size
  filesStatus
  filesCount
  hasFilesInfo
  singleFile
  fileType
  sources {
    key
    name
  }
  seeders
  leechers
  tagNames
  magnetUri
  createdAt
  updatedAt
}
    `;
export const ContentFragmentDoc = gql`
    fragment Content on Content {
  type
  source
  id
  metadataSource {
    key
    name
  }
  title
  releaseDate
  releaseYear
  overview
  runtime
  voteAverage
  voteCount
  originalLanguage {
    id
    name
  }
  attributes {
    metadataSource {
      key
      name
    }
    source
    key
    value
    createdAt
    updatedAt
  }
  collections {
    metadataSource {
      key
      name
    }
    type
    source
    id
    name
    createdAt
    updatedAt
  }
  externalLinks {
    metadataSource {
      key
      name
    }
    url
  }
  createdAt
  updatedAt
}
    `;
export const TorrentFileFragmentDoc = gql`
    fragment TorrentFile on TorrentFile {
  infoHash
  index
  path
  size
  fileType
  createdAt
  updatedAt
}
    `;
export const TorrentContentFragmentDoc = gql`
    fragment TorrentContent on TorrentContent {
  id
  infoHash
  contentType
  title
  torrent {
    ...Torrent
  }
  content {
    ...Content
  }
  languages {
    id
    name
  }
  episodes {
    label
    seasons {
      season
      episodes
    }
  }
  video3d
  videoCodec
  videoModifier
  videoResolution
  videoSource
  seeders
  leechers
  peersUpdatedAt
  publishedAt
  createdAt
  updatedAt
  matchedFiles {
    ...TorrentFile
  }
  matchedFilesCount
}
    ${TorrentFragmentDoc}
${ContentFragmentDoc}
${TorrentFileFragmentDoc}`;
export const TorrentContentSearchResultFragmentDoc = gql`
    fragment TorrentContentSearchResult on TorrentContentSearchResult {
  items {
    ...TorrentContent
  }
  totalCount
  totalCountIsEstimate
  hasNextPage
  aggregations {
    contentType {
      value
      label
      count
      isEstimate
    }
    torrentSource {
      value
      label
      count
      isEstimate
    }
    torrentTag {
      value
      label
      count
      isEstimate
    }
    torrentFileType {
      value
      label
      count
      isEstimate
    }
    language {
      value
      label
      count
      isEstimate
    }
    genre {
      value
      label
      count
      isEstimate
    }
    releaseYear {
      value
      label
      count
      isEstimate
    }
    videoResolution {
      value
      label
      count
      isEstimate
    }
    videoSource {
      value
      label
      count
      isEstimate
    }
  }
}
    ${TorrentContentFragmentDoc}`;
export const TorrentFilesQueryResultFragmentDoc = gql`
    fragment TorrentFilesQueryResult on TorrentFilesQueryResult {
  items {
    ...TorrentFile
  }
  totalCount
  hasNextPage
}
    ${TorrentFileFragmentDoc}`;
export const AuthChangePasswordDocument = gql`
    mutation AuthChangePassword($currentPassword: String!, $newPassword: String!) {
  auth {
    changePassword(currentPassword: $currentPassword, newPassword: $newPassword)
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class AuthChangePasswordGQL extends Apollo.Mutation<AuthChangePasswordMutation, AuthChangePasswordMutationVariables> {
    override document = AuthChangePasswordDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const AuthCreateApiKeyDocument = gql`
    mutation AuthCreateAPIKey($input: AuthCreateAPIKeyInput!) {
  auth {
    createAPIKey(input: $input) {
      apiKey {
        ...AuthAPIKeyFields
      }
      token
    }
  }
}
    ${AuthApiKeyFieldsFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class AuthCreateApiKeyGQL extends Apollo.Mutation<AuthCreateApiKeyMutation, AuthCreateApiKeyMutationVariables> {
    override document = AuthCreateApiKeyDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const AuthCreateUserDocument = gql`
    mutation AuthCreateUser($input: AuthCreateUserInput!) {
  auth {
    createUser(input: $input) {
      ...AuthUserFields
    }
  }
}
    ${AuthUserFieldsFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class AuthCreateUserGQL extends Apollo.Mutation<AuthCreateUserMutation, AuthCreateUserMutationVariables> {
    override document = AuthCreateUserDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const AuthDeleteApiKeyDocument = gql`
    mutation AuthDeleteAPIKey($id: ID!) {
  auth {
    deleteAPIKey(id: $id)
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class AuthDeleteApiKeyGQL extends Apollo.Mutation<AuthDeleteApiKeyMutation, AuthDeleteApiKeyMutationVariables> {
    override document = AuthDeleteApiKeyDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const AuthDeleteUserDocument = gql`
    mutation AuthDeleteUser($id: ID!) {
  auth {
    deleteUser(id: $id)
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class AuthDeleteUserGQL extends Apollo.Mutation<AuthDeleteUserMutation, AuthDeleteUserMutationVariables> {
    override document = AuthDeleteUserDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const AuthLoginDocument = gql`
    mutation AuthLogin($username: String!, $password: String!) {
  auth {
    login(username: $username, password: $password) {
      token
      user {
        ...AuthUserFields
      }
    }
  }
}
    ${AuthUserFieldsFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class AuthLoginGQL extends Apollo.Mutation<AuthLoginMutation, AuthLoginMutationVariables> {
    override document = AuthLoginDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const AuthSetupInitialAdminDocument = gql`
    mutation AuthSetupInitialAdmin($username: String!, $password: String!) {
  auth {
    setupInitialAdmin(username: $username, password: $password) {
      token
      user {
        ...AuthUserFields
      }
    }
  }
}
    ${AuthUserFieldsFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class AuthSetupInitialAdminGQL extends Apollo.Mutation<AuthSetupInitialAdminMutation, AuthSetupInitialAdminMutationVariables> {
    override document = AuthSetupInitialAdminDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const AuthUpdateUserDocument = gql`
    mutation AuthUpdateUser($input: AuthUpdateUserInput!) {
  auth {
    updateUser(input: $input) {
      ...AuthUserFields
    }
  }
}
    ${AuthUserFieldsFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class AuthUpdateUserGQL extends Apollo.Mutation<AuthUpdateUserMutation, AuthUpdateUserMutationVariables> {
    override document = AuthUpdateUserDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const BittorrentSendTorrentsDocument = gql`
    mutation BittorrentSendTorrents($input: BittorrentSendInput!) {
  bittorrent {
    sendTorrents(input: $input) {
      client
      sent
      failed
      items {
        infoHash
        ok
        error
      }
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class BittorrentSendTorrentsGQL extends Apollo.Mutation<BittorrentSendTorrentsMutation, BittorrentSendTorrentsMutationVariables> {
    override document = BittorrentSendTorrentsDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const BittorrentTestClientDocument = gql`
    mutation BittorrentTestClient($clientId: String!) {
  bittorrent {
    testClient(clientId: $clientId) {
      ok
      version
      error
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class BittorrentTestClientGQL extends Apollo.Mutation<BittorrentTestClientMutation, BittorrentTestClientMutationVariables> {
    override document = BittorrentTestClientDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const ProwlarrSyncNowDocument = gql`
    mutation ProwlarrSyncNow($indexerId: Int) {
  prowlarr {
    syncNow(indexerId: $indexerId) {
      started
      alreadyRunning
      indexersSynced
      indexersFailed
      itemsFound
      imported
      failed
      errors
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class ProwlarrSyncNowGQL extends Apollo.Mutation<ProwlarrSyncNowMutation, ProwlarrSyncNowMutationVariables> {
    override document = ProwlarrSyncNowDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const QueueEnqueueReprocessTorrentsBatchDocument = gql`
    mutation QueueEnqueueReprocessTorrentsBatch($input: QueueEnqueueReprocessTorrentsBatchInput!) {
  queue {
    enqueueReprocessTorrentsBatch(input: $input)
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class QueueEnqueueReprocessTorrentsBatchGQL extends Apollo.Mutation<QueueEnqueueReprocessTorrentsBatchMutation, QueueEnqueueReprocessTorrentsBatchMutationVariables> {
    override document = QueueEnqueueReprocessTorrentsBatchDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const QueuePurgeJobsDocument = gql`
    mutation QueuePurgeJobs($input: QueuePurgeJobsInput!) {
  queue {
    purgeJobs(input: $input)
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class QueuePurgeJobsGQL extends Apollo.Mutation<QueuePurgeJobsMutation, QueuePurgeJobsMutationVariables> {
    override document = QueuePurgeJobsDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const RssFeedCreateDocument = gql`
    mutation RssFeedCreate($input: RssFeedCreateInput!) {
  rssFeed {
    create(input: $input) {
      ...RssFeedFields
    }
  }
}
    ${RssFeedFieldsFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class RssFeedCreateGQL extends Apollo.Mutation<RssFeedCreateMutation, RssFeedCreateMutationVariables> {
    override document = RssFeedCreateDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const RssFeedDeleteDocument = gql`
    mutation RssFeedDelete($id: ID!) {
  rssFeed {
    delete(id: $id)
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class RssFeedDeleteGQL extends Apollo.Mutation<RssFeedDeleteMutation, RssFeedDeleteMutationVariables> {
    override document = RssFeedDeleteDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const RssFeedPollNowDocument = gql`
    mutation RssFeedPollNow($id: ID!) {
  rssFeed {
    pollNow(id: $id) {
      feed {
        ...RssFeedFields
      }
      itemsFound
      imported
      failed
      metadataPending
      error
    }
  }
}
    ${RssFeedFieldsFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class RssFeedPollNowGQL extends Apollo.Mutation<RssFeedPollNowMutation, RssFeedPollNowMutationVariables> {
    override document = RssFeedPollNowDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const RssFeedTestUrlDocument = gql`
    mutation RssFeedTestUrl($input: RssFeedTestUrlInput!) {
  rssFeed {
    testUrl(input: $input) {
      ok
      itemsFound
      sampleTitles
      error
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class RssFeedTestUrlGQL extends Apollo.Mutation<RssFeedTestUrlMutation, RssFeedTestUrlMutationVariables> {
    override document = RssFeedTestUrlDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const RssFeedUpdateDocument = gql`
    mutation RssFeedUpdate($input: RssFeedUpdateInput!) {
  rssFeed {
    update(input: $input) {
      ...RssFeedFields
    }
  }
}
    ${RssFeedFieldsFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class RssFeedUpdateGQL extends Apollo.Mutation<RssFeedUpdateMutation, RssFeedUpdateMutationVariables> {
    override document = RssFeedUpdateDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const SavedSearchCreateDocument = gql`
    mutation SavedSearchCreate($input: SavedSearchCreateInput!) {
  savedSearch {
    create(input: $input) {
      ...SavedSearchFields
    }
  }
}
    ${SavedSearchFieldsFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class SavedSearchCreateGQL extends Apollo.Mutation<SavedSearchCreateMutation, SavedSearchCreateMutationVariables> {
    override document = SavedSearchCreateDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const SavedSearchDeleteDocument = gql`
    mutation SavedSearchDelete($id: ID!) {
  savedSearch {
    delete(id: $id)
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class SavedSearchDeleteGQL extends Apollo.Mutation<SavedSearchDeleteMutation, SavedSearchDeleteMutationVariables> {
    override document = SavedSearchDeleteDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const SavedSearchUpdateDocument = gql`
    mutation SavedSearchUpdate($input: SavedSearchUpdateInput!) {
  savedSearch {
    update(input: $input) {
      ...SavedSearchFields
    }
  }
}
    ${SavedSearchFieldsFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class SavedSearchUpdateGQL extends Apollo.Mutation<SavedSearchUpdateMutation, SavedSearchUpdateMutationVariables> {
    override document = SavedSearchUpdateDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const TorrentDeleteDocument = gql`
    mutation TorrentDelete($infoHashes: [Hash20!]!) {
  torrent {
    delete(infoHashes: $infoHashes)
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class TorrentDeleteGQL extends Apollo.Mutation<TorrentDeleteMutation, TorrentDeleteMutationVariables> {
    override document = TorrentDeleteDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const TorrentDeleteBySearchDocument = gql`
    mutation TorrentDeleteBySearch($search: TorrentContentSearchQueryInput!) {
  torrent {
    deleteBySearch(search: $search) {
      affectedCount
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class TorrentDeleteBySearchGQL extends Apollo.Mutation<TorrentDeleteBySearchMutation, TorrentDeleteBySearchMutationVariables> {
    override document = TorrentDeleteBySearchDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const TorrentDeleteTagsDocument = gql`
    mutation TorrentDeleteTags($infoHashes: [Hash20!], $tagNames: [String!]) {
  torrent {
    deleteTags(infoHashes: $infoHashes, tagNames: $tagNames)
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class TorrentDeleteTagsGQL extends Apollo.Mutation<TorrentDeleteTagsMutation, TorrentDeleteTagsMutationVariables> {
    override document = TorrentDeleteTagsDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const TorrentDeleteTagsBySearchDocument = gql`
    mutation TorrentDeleteTagsBySearch($search: TorrentContentSearchQueryInput!, $tagNames: [String!]!) {
  torrent {
    deleteTagsBySearch(search: $search, tagNames: $tagNames) {
      affectedCount
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class TorrentDeleteTagsBySearchGQL extends Apollo.Mutation<TorrentDeleteTagsBySearchMutation, TorrentDeleteTagsBySearchMutationVariables> {
    override document = TorrentDeleteTagsBySearchDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const TorrentPutTagsDocument = gql`
    mutation TorrentPutTags($infoHashes: [Hash20!]!, $tagNames: [String!]!) {
  torrent {
    putTags(infoHashes: $infoHashes, tagNames: $tagNames)
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class TorrentPutTagsGQL extends Apollo.Mutation<TorrentPutTagsMutation, TorrentPutTagsMutationVariables> {
    override document = TorrentPutTagsDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const TorrentPutTagsBySearchDocument = gql`
    mutation TorrentPutTagsBySearch($search: TorrentContentSearchQueryInput!, $tagNames: [String!]!) {
  torrent {
    putTagsBySearch(search: $search, tagNames: $tagNames) {
      affectedCount
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class TorrentPutTagsBySearchGQL extends Apollo.Mutation<TorrentPutTagsBySearchMutation, TorrentPutTagsBySearchMutationVariables> {
    override document = TorrentPutTagsBySearchDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const TorrentRefreshPeersDocument = gql`
    mutation TorrentRefreshPeers($infoHashes: [Hash20!]!) {
  torrent {
    refreshPeers(infoHashes: $infoHashes) {
      items {
        infoHash
        seeders
        leechers
        peersUpdatedAt
        error
      }
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class TorrentRefreshPeersGQL extends Apollo.Mutation<TorrentRefreshPeersMutation, TorrentRefreshPeersMutationVariables> {
    override document = TorrentRefreshPeersDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const TorrentReprocessDocument = gql`
    mutation TorrentReprocess($input: TorrentReprocessInput!) {
  torrent {
    reprocess(input: $input)
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class TorrentReprocessGQL extends Apollo.Mutation<TorrentReprocessMutation, TorrentReprocessMutationVariables> {
    override document = TorrentReprocessDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const TorrentReprocessBySearchDocument = gql`
    mutation TorrentReprocessBySearch($input: TorrentReprocessBySearchInput!) {
  torrent {
    reprocessBySearch(input: $input) {
      affectedCount
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class TorrentReprocessBySearchGQL extends Apollo.Mutation<TorrentReprocessBySearchMutation, TorrentReprocessBySearchMutationVariables> {
    override document = TorrentReprocessBySearchDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const TorrentSetTagsDocument = gql`
    mutation TorrentSetTags($infoHashes: [Hash20!]!, $tagNames: [String!]!) {
  torrent {
    setTags(infoHashes: $infoHashes, tagNames: $tagNames)
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class TorrentSetTagsGQL extends Apollo.Mutation<TorrentSetTagsMutation, TorrentSetTagsMutationVariables> {
    override document = TorrentSetTagsDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const TorrentSetTagsBySearchDocument = gql`
    mutation TorrentSetTagsBySearch($search: TorrentContentSearchQueryInput!, $tagNames: [String!]!) {
  torrent {
    setTagsBySearch(search: $search, tagNames: $tagNames) {
      affectedCount
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class TorrentSetTagsBySearchGQL extends Apollo.Mutation<TorrentSetTagsBySearchMutation, TorrentSetTagsBySearchMutationVariables> {
    override document = TorrentSetTagsBySearchDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const AuthApiKeysDocument = gql`
    query AuthAPIKeys($allUsers: Boolean) {
  auth {
    apiKeys(allUsers: $allUsers) {
      ...AuthAPIKeyFields
    }
  }
}
    ${AuthApiKeyFieldsFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class AuthApiKeysGQL extends Apollo.Query<AuthApiKeysQuery, AuthApiKeysQueryVariables> {
    override document = AuthApiKeysDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const AuthMeDocument = gql`
    query AuthMe {
  auth {
    me {
      authenticated
      authMethod
      role
      username
      user {
        ...AuthUserFields
      }
    }
  }
}
    ${AuthUserFieldsFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class AuthMeGQL extends Apollo.Query<AuthMeQuery, AuthMeQueryVariables> {
    override document = AuthMeDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const AuthStatusDocument = gql`
    query AuthStatus {
  auth {
    status {
      enabled
      allowAnonymousRead
      hasUsers
      proxyEnabled
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class AuthStatusGQL extends Apollo.Query<AuthStatusQuery, AuthStatusQueryVariables> {
    override document = AuthStatusDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const AuthUsersDocument = gql`
    query AuthUsers {
  auth {
    users {
      ...AuthUserFields
    }
  }
}
    ${AuthUserFieldsFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class AuthUsersGQL extends Apollo.Query<AuthUsersQuery, AuthUsersQueryVariables> {
    override document = AuthUsersDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const BittorrentClientsDocument = gql`
    query BittorrentClients {
  bittorrent {
    clients {
      id
      name
      enabled
      configured
      url
      defaultCategory
      defaultSavePath
      defaultPaused
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class BittorrentClientsGQL extends Apollo.Query<BittorrentClientsQuery, BittorrentClientsQueryVariables> {
    override document = BittorrentClientsDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const HealthCheckDocument = gql`
    query HealthCheck {
  health {
    status
    checks {
      key
      status
      timestamp
      error
    }
  }
  workers {
    listAll {
      workers {
        key
        started
      }
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class HealthCheckGQL extends Apollo.Query<HealthCheckQuery, HealthCheckQueryVariables> {
    override document = HealthCheckDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const ProwlarrStatusDocument = gql`
    query ProwlarrStatus {
  prowlarr {
    status {
      enabled
      configured
      url
      pollIntervalSeconds
      syncing
      indexers {
        indexerId
        name
        slug
        lastGuid
        lastPubDate
        lastSyncedAt
        lastError
        lastItemCount
        totalImported
        updatedAt
      }
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class ProwlarrStatusGQL extends Apollo.Query<ProwlarrStatusQuery, ProwlarrStatusQueryVariables> {
    override document = ProwlarrStatusDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const QueueJobsDocument = gql`
    query QueueJobs($input: QueueJobsQueryInput!) {
  queue {
    jobs(input: $input) {
      ...QueueJobsQueryResult
    }
  }
}
    ${QueueJobsQueryResultFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class QueueJobsGQL extends Apollo.Query<QueueJobsQuery, QueueJobsQueryVariables> {
    override document = QueueJobsDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const QueueMetricsDocument = gql`
    query QueueMetrics($input: QueueMetricsQueryInput!) {
  queue {
    metrics(input: $input) {
      buckets {
        queue
        status
        createdAtBucket
        ranAtBucket
        count
        latency
      }
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class QueueMetricsGQL extends Apollo.Query<QueueMetricsQuery, QueueMetricsQueryVariables> {
    override document = QueueMetricsDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const RssFeedListDocument = gql`
    query RssFeedList {
  rssFeed {
    list {
      items {
        ...RssFeedFields
      }
    }
  }
}
    ${RssFeedFieldsFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class RssFeedListGQL extends Apollo.Query<RssFeedListQuery, RssFeedListQueryVariables> {
    override document = RssFeedListDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const SavedSearchListDocument = gql`
    query SavedSearchList {
  savedSearch {
    list {
      items {
        ...SavedSearchFields
      }
    }
  }
}
    ${SavedSearchFieldsFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class SavedSearchListGQL extends Apollo.Query<SavedSearchListQuery, SavedSearchListQueryVariables> {
    override document = SavedSearchListDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const TorrentContentSearchDocument = gql`
    query TorrentContentSearch($input: TorrentContentSearchQueryInput!) {
  torrentContent {
    search(input: $input) {
      ...TorrentContentSearchResult
    }
  }
}
    ${TorrentContentSearchResultFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class TorrentContentSearchGQL extends Apollo.Query<TorrentContentSearchQuery, TorrentContentSearchQueryVariables> {
    override document = TorrentContentSearchDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const TorrentFilesDocument = gql`
    query TorrentFiles($input: TorrentFilesQueryInput!) {
  torrent {
    files(input: $input) {
      ...TorrentFilesQueryResult
    }
  }
}
    ${TorrentFilesQueryResultFragmentDoc}`;

  @Injectable({
    providedIn: 'root'
  })
  export class TorrentFilesGQL extends Apollo.Query<TorrentFilesQuery, TorrentFilesQueryVariables> {
    override document = TorrentFilesDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const TorrentMetricsDocument = gql`
    query TorrentMetrics($input: TorrentMetricsQueryInput!) {
  torrent {
    metrics(input: $input) {
      buckets {
        source
        updated
        bucket
        count
      }
    }
    listSources {
      sources {
        key
        name
      }
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class TorrentMetricsGQL extends Apollo.Query<TorrentMetricsQuery, TorrentMetricsQueryVariables> {
    override document = TorrentMetricsDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const TorrentSuggestTagsDocument = gql`
    query TorrentSuggestTags($input: SuggestTagsQueryInput!) {
  torrent {
    suggestTags(input: $input) {
      suggestions {
        name
        count
      }
    }
  }
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class TorrentSuggestTagsGQL extends Apollo.Query<TorrentSuggestTagsQuery, TorrentSuggestTagsQueryVariables> {
    override document = TorrentSuggestTagsDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }
export const VersionDocument = gql`
    query Version {
  version
}
    `;

  @Injectable({
    providedIn: 'root'
  })
  export class VersionGQL extends Apollo.Query<VersionQuery, VersionQueryVariables> {
    override document = VersionDocument;
    
    constructor(apollo: Apollo.Apollo) {
      super(apollo);
    }
  }