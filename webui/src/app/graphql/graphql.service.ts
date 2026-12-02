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
      .pipe(map((r) => r.data.torrent.suggestTags));
  }

  savedSearchList(): Observable<generated.SavedSearchFieldsFragment[]> {
    return this.apollo
      .query<generated.SavedSearchListQuery>({
        query: generated.SavedSearchListDocument,
        fetchPolicy,
      })
      .pipe(map((r) => r.data.savedSearch.list.items));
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
}

const fetchPolicy = "no-cache";
