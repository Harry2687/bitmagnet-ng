import { Component, EventEmitter, inject, Input, Output } from "@angular/core";
import { Apollo } from "apollo-angular";
import { catchError, EMPTY, finalize, map, Observable } from "rxjs";
import * as generated from "../graphql/generated";
import { AppModule } from "../app.module";
import { ErrorsService } from "../errors/errors.service";

@Component({
  selector: "app-torrent-reprocess",
  standalone: true,
  imports: [AppModule],
  templateUrl: "./torrent-reprocess.component.html",
  styleUrl: "./torrent-reprocess.component.scss",
})
export class TorrentReprocessComponent {
  @Input() infoHashes: string[] = [];
  @Input() searchInput?: generated.TorrentContentSearchQueryInput;
  apollo = inject(Apollo);
  errors = inject(ErrorsService);

  classifierRematch = false;
  apisDisabled = true;
  localSearchDisabled = true;
  busy = false;

  @Output() updated = new EventEmitter<null>();

  get canReprocess(): boolean {
    return !this.busy && (!!this.searchInput || this.infoHashes.length > 0);
  }

  reprocess() {
    if (!this.canReprocess) {
      return;
    }
    this.busy = true;
    const mutation$: Observable<unknown> = this.searchInput
      ? this.apollo.mutate<
          generated.TorrentReprocessBySearchMutation,
          generated.TorrentReprocessBySearchMutationVariables
        >({
          mutation: generated.TorrentReprocessBySearchDocument,
          variables: {
            input: {
              search: this.searchInput,
              classifierRematch: this.classifierRematch,
              apisDisabled: this.apisDisabled,
              localSearchDisabled: this.localSearchDisabled,
            },
          },
        })
      : this.apollo.mutate<
          generated.TorrentReprocessMutation,
          generated.TorrentReprocessMutationVariables
        >({
          mutation: generated.TorrentReprocessDocument,
          variables: {
            input: {
              infoHashes: this.infoHashes,
              classifierRematch: this.classifierRematch,
              apisDisabled: this.apisDisabled,
              localSearchDisabled: this.localSearchDisabled,
            },
          },
        });

    mutation$
      .pipe(
        catchError((err: Error) => {
          this.errors.addError(`Error reprocessing torrents: ${err.message}`);
          return EMPTY;
        }),
        finalize(() => {
          this.busy = false;
        }),
        map(() => {
          this.updated.emit(null);
        }),
      )
      .subscribe();
  }
}
