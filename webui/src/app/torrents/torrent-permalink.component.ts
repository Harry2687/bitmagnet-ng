import { Component, DestroyRef, inject, OnInit } from "@angular/core";
import { takeUntilDestroyed } from "@angular/core/rxjs-interop";
import { ActivatedRoute, Router } from "@angular/router";
import { Apollo } from "apollo-angular";
import { catchError, EMPTY, switchMap } from "rxjs";
import * as generated from "../graphql/generated";
import { GraphQLModule } from "../graphql/graphql.module";
import { AppModule } from "../app.module";
import { DocumentTitleComponent } from "../layout/document-title.component";
import { TorrentContentComponent } from "./torrent-content.component";
import { contentTypeInfo } from "./content-types";
import { TorrentChipsComponent } from "./torrent-chips.component";

@Component({
  selector: "app-torrent-permalink",
  standalone: true,
  imports: [
    AppModule,
    GraphQLModule,
    TorrentContentComponent,
    TorrentChipsComponent,
    DocumentTitleComponent,
  ],
  templateUrl: "./torrent-permalink.component.html",
  styleUrl: "./torrent-permalink.component.scss",
})
export class TorrentPermalinkComponent implements OnInit {
  private destroyRef = inject(DestroyRef);
  private route = inject(ActivatedRoute);
  private router = inject(Router);
  private apollo = inject(Apollo);
  torrentContent: generated.TorrentContent | undefined;

  ngOnInit() {
    this.route.paramMap
      .pipe(
        switchMap((params) => {
          const infoHash = params.get("infoHash");
          if (
            typeof infoHash !== "string" ||
            !/^[0-9a-f]{40}$/.test(infoHash)
          ) {
            this.notFound();
            return EMPTY;
          }
          return this.apollo
            .query<
              generated.TorrentContentSearchQuery,
              generated.TorrentContentSearchQueryVariables
            >({
              query: generated.TorrentContentSearchDocument,
              variables: {
                input: {
                  infoHashes: [infoHash],
                },
              },
              fetchPolicy: "no-cache",
            })
            .pipe(catchError(() => EMPTY));
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((result) => {
        const items = result.data!.torrentContent.search.items;
        if (items.length === 0) {
          this.notFound();
          return;
        }
        this.torrentContent = items[0];
      });
  }

  private notFound() {
    void this.router.navigate(["/not-found"], {
      skipLocationChange: true,
    });
  }

  protected readonly contentTypeInfo = contentTypeInfo;
}
