import { ComponentFixture, TestBed } from "@angular/core/testing";
import { BehaviorSubject, of } from "rxjs";

import { appConfig } from "../app.config";
import * as generated from "../graphql/generated";
import { GraphQLService } from "../graphql/graphql.service";
import { TorrentsBulkActionsComponent } from "./torrents-bulk-actions.component";

const makeTorrentContent = (infoHash: string): generated.TorrentContent => {
  const date = new Date().toISOString();
  return {
    id: `${infoHash}:?:?:?`,
    infoHash,
    title: `Torrent ${infoHash}`,
    torrent: {
      name: `Torrent ${infoHash}`,
      infoHash,
      size: 1024,
      filesStatus: "single",
      hasFilesInfo: true,
      magnetUri: `magnet:?xt=urn:btih:${infoHash}`,
      sources: [],
      tagNames: [],
      createdAt: date,
      updatedAt: date,
    },
    publishedAt: date,
    createdAt: date,
    updatedAt: date,
    matchedFilesCount: 0,
  };
};

describe("TorrentsBulkActionsComponent", () => {
  let component: TorrentsBulkActionsComponent;
  let fixture: ComponentFixture<TorrentsBulkActionsComponent>;
  let graphQLService: GraphQLService;

  beforeEach(async () => {
    await TestBed.configureTestingModule(appConfig).compileComponents();

    fixture = TestBed.createComponent(TorrentsBulkActionsComponent);
    component = fixture.componentInstance;
    graphQLService = fixture.debugElement.injector.get(GraphQLService);
  });

  it("should create", () => {
    fixture.detectChanges();
    expect(component).toBeTruthy();
  });

  it("enables select-all-matching when full page is selected and more matches exist", () => {
    const selected$ = new BehaviorSubject<generated.TorrentContent[]>([
      makeTorrentContent("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"),
      makeTorrentContent("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"),
    ]);
    const search$ =
      new BehaviorSubject<generated.TorrentContentSearchQueryInput>({
        queryString: "ubuntu",
      });

    component.selectedItems$ = selected$;
    component.searchInput$ = search$;
    component.pageItemCount = 2;
    component.totalCount = 25;
    fixture.detectChanges();

    expect(component.canSelectAllMatching).toBeTrue();
    component.enableSelectAllMatching();
    expect(component.selectAllMatching).toBeTrue();

    // Changing search filters must reset selectAllMatching.
    search$.next({ queryString: "debian" });
    expect(component.selectAllMatching).toBeFalse();

    // Re-enabling and then deselecting one row must also reset selectAllMatching.
    component.enableSelectAllMatching();
    expect(component.selectAllMatching).toBeTrue();
    selected$.next([
      makeTorrentContent("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"),
    ]);
    expect(component.selectAllMatching).toBeFalse();
  });

  it("routes delete and tag mutations to BySearch endpoints when selectAllMatching is active", () => {
    const selected$ = new BehaviorSubject<generated.TorrentContent[]>([
      makeTorrentContent("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"),
    ]);
    const searchInput: generated.TorrentContentSearchQueryInput = {
      queryString: "ubuntu",
      sizeRange: { min: 1000 },
    };
    const search$ =
      new BehaviorSubject<generated.TorrentContentSearchQueryInput>(
        searchInput,
      );

    component.selectedItems$ = selected$;
    component.searchInput$ = search$;
    component.pageItemCount = 1;
    component.totalCount = 50;
    fixture.detectChanges();
    component.enableSelectAllMatching();

    const putSpy = spyOn(
      graphQLService,
      "torrentPutTagsBySearch",
    ).and.returnValue(of({ affectedCount: 50 }));
    component.editedTags = ["linux"];
    component.putTags();
    expect(putSpy).toHaveBeenCalledWith({
      search: searchInput,
      tagNames: ["linux"],
    });

    const deleteSpy = spyOn(
      graphQLService,
      "torrentDeleteBySearch",
    ).and.returnValue(of({ affectedCount: 50 }));
    component.deleteTorrents();
    expect(deleteSpy).toHaveBeenCalledWith({ search: searchInput });
    expect(component.selectAllMatching).toBeFalse();
  });
});
