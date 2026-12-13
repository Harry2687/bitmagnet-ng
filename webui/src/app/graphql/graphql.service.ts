import { Injectable } from "@angular/core";
import { map, Observable } from "rxjs";
import { Apollo } from "apollo-angular";
import * as generated from "./generated";

@Injectable()
export class GraphQLService {
  constructor(private readonly apollo: Apollo) {}

  torrentDelete(
    input: generated.TorrentDeleteMutationVariables,
  ): Observable<void> {
    return this.apollo
      .mutate<
        generated.TorrentDeleteMutation,
        generated.TorrentDeleteMutationVariables
      >({
        mutation: generated.TorrentDeleteDocument,
        variables: input,
        fetchPolicy,
      })
      .pipe(map(() => void 0));
  }

  torrentDeleteBySearch(
    input: generated.TorrentDeleteBySearchMutationVariables,
  ): Observable<generated.TorrentBulkActionResult> {
    return this.apollo
      .mutate<
        generated.TorrentDeleteBySearchMutation,
        generated.TorrentDeleteBySearchMutationVariables
      >({
        mutation: generated.TorrentDeleteBySearchDocument,
        variables: input,
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.torrent.deleteBySearch));
  }

  torrentPutTags(
    input: generated.TorrentPutTagsMutationVariables,
  ): Observable<void> {
    return this.apollo
      .mutate<
        generated.TorrentPutTagsMutation,
        generated.TorrentPutTagsMutationVariables
      >({
        mutation: generated.TorrentPutTagsDocument,
        variables: input,
        fetchPolicy,
      })
      .pipe(map(() => void 0));
  }

  torrentPutTagsBySearch(
    input: generated.TorrentPutTagsBySearchMutationVariables,
  ): Observable<generated.TorrentBulkActionResult> {
    return this.apollo
      .mutate<
        generated.TorrentPutTagsBySearchMutation,
        generated.TorrentPutTagsBySearchMutationVariables
      >({
        mutation: generated.TorrentPutTagsBySearchDocument,
        variables: input,
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.torrent.putTagsBySearch));
  }

  torrentSetTags(
    input: generated.TorrentSetTagsMutationVariables,
  ): Observable<void> {
    return this.apollo
      .mutate<
        generated.TorrentSetTagsMutation,
        generated.TorrentSetTagsMutationVariables
      >({
        mutation: generated.TorrentSetTagsDocument,
        variables: input,
        fetchPolicy,
      })
      .pipe(map(() => void 0));
  }

  torrentSetTagsBySearch(
    input: generated.TorrentSetTagsBySearchMutationVariables,
  ): Observable<generated.TorrentBulkActionResult> {
    return this.apollo
      .mutate<
        generated.TorrentSetTagsBySearchMutation,
        generated.TorrentSetTagsBySearchMutationVariables
      >({
        mutation: generated.TorrentSetTagsBySearchDocument,
        variables: input,
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.torrent.setTagsBySearch));
  }

  torrentDeleteTags(
    input: generated.TorrentDeleteTagsMutationVariables,
  ): Observable<void> {
    return this.apollo
      .mutate<
        generated.TorrentDeleteTagsMutation,
        generated.TorrentDeleteTagsMutationVariables
      >({
        mutation: generated.TorrentDeleteTagsDocument,
        variables: input,
        fetchPolicy,
      })
      .pipe(map(() => void 0));
  }

  torrentDeleteTagsBySearch(
    input: generated.TorrentDeleteTagsBySearchMutationVariables,
  ): Observable<generated.TorrentBulkActionResult> {
    return this.apollo
      .mutate<
        generated.TorrentDeleteTagsBySearchMutation,
        generated.TorrentDeleteTagsBySearchMutationVariables
      >({
        mutation: generated.TorrentDeleteTagsBySearchDocument,
        variables: input,
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.torrent.deleteTagsBySearch));
  }

  torrentReprocessBySearch(
    input: generated.TorrentReprocessBySearchMutationVariables,
  ): Observable<generated.TorrentBulkActionResult> {
    return this.apollo
      .mutate<
        generated.TorrentReprocessBySearchMutation,
        generated.TorrentReprocessBySearchMutationVariables
      >({
        mutation: generated.TorrentReprocessBySearchDocument,
        variables: input,
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.torrent.reprocessBySearch));
  }

  torrentRefreshPeers(
    input: generated.TorrentRefreshPeersMutationVariables,
  ): Observable<generated.TorrentPeersRefreshResult> {
    return this.apollo
      .mutate<
        generated.TorrentRefreshPeersMutation,
        generated.TorrentRefreshPeersMutationVariables
      >({
        mutation: generated.TorrentRefreshPeersDocument,
        variables: input,
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.torrent.refreshPeers));
  }

  torrentSuggestTags(
    input: generated.TorrentSuggestTagsQueryVariables,
  ): Observable<generated.TorrentSuggestTagsResult> {
    return this.apollo
      .query<
        generated.TorrentSuggestTagsQuery,
        generated.TorrentSuggestTagsQueryVariables
      >({
        query: generated.TorrentSuggestTagsDocument,
        variables: input,
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.torrent.suggestTags));
  }

  savedSearchList(): Observable<generated.SavedSearchFieldsFragment[]> {
    return this.apollo
      .query<generated.SavedSearchListQuery>({
        query: generated.SavedSearchListDocument,
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.savedSearch.list.items));
  }

  savedSearchCreate(
    input: generated.SavedSearchCreateInput,
  ): Observable<generated.SavedSearchFieldsFragment> {
    return this.apollo
      .mutate<
        generated.SavedSearchCreateMutation,
        generated.SavedSearchCreateMutationVariables
      >({
        mutation: generated.SavedSearchCreateDocument,
        variables: { input },
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.savedSearch.create));
  }

  savedSearchUpdate(
    input: generated.SavedSearchUpdateInput,
  ): Observable<generated.SavedSearchFieldsFragment> {
    return this.apollo
      .mutate<
        generated.SavedSearchUpdateMutation,
        generated.SavedSearchUpdateMutationVariables
      >({
        mutation: generated.SavedSearchUpdateDocument,
        variables: { input },
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.savedSearch.update));
  }

  savedSearchDelete(id: string): Observable<void> {
    return this.apollo
      .mutate<
        generated.SavedSearchDeleteMutation,
        generated.SavedSearchDeleteMutationVariables
      >({
        mutation: generated.SavedSearchDeleteDocument,
        variables: { id },
        fetchPolicy,
      })
      .pipe(map(() => void 0));
  }

  authStatus(): Observable<generated.AuthStatus> {
    return this.apollo
      .query<generated.AuthStatusQuery>({
        query: generated.AuthStatusDocument,
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.auth.status));
  }

  authMe(): Observable<generated.AuthMeQuery["auth"]["me"]> {
    return this.apollo
      .query<generated.AuthMeQuery>({
        query: generated.AuthMeDocument,
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.auth.me));
  }

  authUsers(): Observable<generated.AuthUserFieldsFragment[]> {
    return this.apollo
      .query<generated.AuthUsersQuery>({
        query: generated.AuthUsersDocument,
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.auth.users));
  }

  authAPIKeys(
    allUsers?: boolean,
  ): Observable<generated.AuthApiKeyFieldsFragment[]> {
    return this.apollo
      .query<generated.AuthApiKeysQuery, generated.AuthApiKeysQueryVariables>({
        query: generated.AuthApiKeysDocument,
        variables: { allUsers },
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.auth.apiKeys));
  }

  authSetupInitialAdmin(
    username: string,
    password: string,
  ): Observable<
    generated.AuthSetupInitialAdminMutation["auth"]["setupInitialAdmin"]
  > {
    return this.apollo
      .mutate<
        generated.AuthSetupInitialAdminMutation,
        generated.AuthSetupInitialAdminMutationVariables
      >({
        mutation: generated.AuthSetupInitialAdminDocument,
        variables: { username, password },
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.auth.setupInitialAdmin));
  }

  authLogin(
    username: string,
    password: string,
  ): Observable<generated.AuthLoginMutation["auth"]["login"]> {
    return this.apollo
      .mutate<
        generated.AuthLoginMutation,
        generated.AuthLoginMutationVariables
      >({
        mutation: generated.AuthLoginDocument,
        variables: { username, password },
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.auth.login));
  }

  authCreateUser(
    input: generated.AuthCreateUserInput,
  ): Observable<generated.AuthUserFieldsFragment> {
    return this.apollo
      .mutate<
        generated.AuthCreateUserMutation,
        generated.AuthCreateUserMutationVariables
      >({
        mutation: generated.AuthCreateUserDocument,
        variables: { input },
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.auth.createUser));
  }

  authUpdateUser(
    input: generated.AuthUpdateUserInput,
  ): Observable<generated.AuthUserFieldsFragment> {
    return this.apollo
      .mutate<
        generated.AuthUpdateUserMutation,
        generated.AuthUpdateUserMutationVariables
      >({
        mutation: generated.AuthUpdateUserDocument,
        variables: { input },
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.auth.updateUser));
  }

  authDeleteUser(id: string): Observable<void> {
    return this.apollo
      .mutate<
        generated.AuthDeleteUserMutation,
        generated.AuthDeleteUserMutationVariables
      >({
        mutation: generated.AuthDeleteUserDocument,
        variables: { id },
        fetchPolicy,
      })
      .pipe(map(() => void 0));
  }

  authChangePassword(
    currentPassword: string,
    newPassword: string,
  ): Observable<void> {
    return this.apollo
      .mutate<
        generated.AuthChangePasswordMutation,
        generated.AuthChangePasswordMutationVariables
      >({
        mutation: generated.AuthChangePasswordDocument,
        variables: { currentPassword, newPassword },
        fetchPolicy,
      })
      .pipe(map(() => void 0));
  }

  authCreateAPIKey(
    input: generated.AuthCreateApiKeyInput,
  ): Observable<generated.AuthCreateApiKeyMutation["auth"]["createAPIKey"]> {
    return this.apollo
      .mutate<
        generated.AuthCreateApiKeyMutation,
        generated.AuthCreateApiKeyMutationVariables
      >({
        mutation: generated.AuthCreateApiKeyDocument,
        variables: { input },
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.auth.createAPIKey));
  }

  authDeleteAPIKey(id: string): Observable<void> {
    return this.apollo
      .mutate<
        generated.AuthDeleteApiKeyMutation,
        generated.AuthDeleteApiKeyMutationVariables
      >({
        mutation: generated.AuthDeleteApiKeyDocument,
        variables: { id },
        fetchPolicy,
      })
      .pipe(map(() => void 0));
  }

  rssFeedList(): Observable<generated.RssFeedFieldsFragment[]> {
    return this.apollo
      .query<generated.RssFeedListQuery>({
        query: generated.RssFeedListDocument,
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.rssFeed.list.items));
  }

  rssFeedCreate(
    input: generated.RssFeedCreateInput,
  ): Observable<generated.RssFeedFieldsFragment> {
    return this.apollo
      .mutate<
        generated.RssFeedCreateMutation,
        generated.RssFeedCreateMutationVariables
      >({
        mutation: generated.RssFeedCreateDocument,
        variables: { input },
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.rssFeed.create));
  }

  rssFeedUpdate(
    input: generated.RssFeedUpdateInput,
  ): Observable<generated.RssFeedFieldsFragment> {
    return this.apollo
      .mutate<
        generated.RssFeedUpdateMutation,
        generated.RssFeedUpdateMutationVariables
      >({
        mutation: generated.RssFeedUpdateDocument,
        variables: { input },
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.rssFeed.update));
  }

  rssFeedDelete(id: string): Observable<void> {
    return this.apollo
      .mutate<
        generated.RssFeedDeleteMutation,
        generated.RssFeedDeleteMutationVariables
      >({
        mutation: generated.RssFeedDeleteDocument,
        variables: { id },
        fetchPolicy,
      })
      .pipe(map(() => void 0));
  }

  rssFeedPollNow(
    id: string,
  ): Observable<generated.RssFeedPollNowMutation["rssFeed"]["pollNow"]> {
    return this.apollo
      .mutate<
        generated.RssFeedPollNowMutation,
        generated.RssFeedPollNowMutationVariables
      >({
        mutation: generated.RssFeedPollNowDocument,
        variables: { id },
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.rssFeed.pollNow));
  }

  rssFeedTestUrl(
    input: generated.RssFeedTestUrlInput,
  ): Observable<generated.RssFeedTestUrlMutation["rssFeed"]["testUrl"]> {
    return this.apollo
      .mutate<
        generated.RssFeedTestUrlMutation,
        generated.RssFeedTestUrlMutationVariables
      >({
        mutation: generated.RssFeedTestUrlDocument,
        variables: { input },
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.rssFeed.testUrl));
  }

  prowlarrStatus(): Observable<
    generated.ProwlarrStatusQuery["prowlarr"]["status"]
  > {
    return this.apollo
      .query<generated.ProwlarrStatusQuery>({
        query: generated.ProwlarrStatusDocument,
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.prowlarr.status));
  }

  prowlarrSyncNow(
    indexerId?: number,
  ): Observable<generated.ProwlarrSyncNowMutation["prowlarr"]["syncNow"]> {
    return this.apollo
      .mutate<
        generated.ProwlarrSyncNowMutation,
        generated.ProwlarrSyncNowMutationVariables
      >({
        mutation: generated.ProwlarrSyncNowDocument,
        variables: { indexerId },
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.prowlarr.syncNow));
  }

  bittorrentClients(): Observable<
    generated.BittorrentClientsQuery["bittorrent"]["clients"]
  > {
    return this.apollo
      .query<generated.BittorrentClientsQuery>({
        query: generated.BittorrentClientsDocument,
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.bittorrent.clients));
  }

  bittorrentSendTorrents(
    input: generated.BittorrentSendInput,
  ): Observable<
    generated.BittorrentSendTorrentsMutation["bittorrent"]["sendTorrents"]
  > {
    return this.apollo
      .mutate<
        generated.BittorrentSendTorrentsMutation,
        generated.BittorrentSendTorrentsMutationVariables
      >({
        mutation: generated.BittorrentSendTorrentsDocument,
        variables: { input },
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.bittorrent.sendTorrents));
  }

  bittorrentTestClient(
    clientId: string,
  ): Observable<
    generated.BittorrentTestClientMutation["bittorrent"]["testClient"]
  > {
    return this.apollo
      .mutate<
        generated.BittorrentTestClientMutation,
        generated.BittorrentTestClientMutationVariables
      >({
        mutation: generated.BittorrentTestClientDocument,
        variables: { clientId },
        fetchPolicy,
      })
      .pipe(map((r) => r.data!.bittorrent.testClient));
  }
}

const fetchPolicy = "no-cache";
