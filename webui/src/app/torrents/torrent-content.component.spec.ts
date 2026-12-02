import { ComponentFixture, TestBed } from "@angular/core/testing";
import { of } from "rxjs";

import { appConfig } from "../app.config";
import { GraphQLService } from "../graphql/graphql.service";
import { TorrentContentComponent } from "./torrent-content.component";

describe("TorrentContentComponent", () => {
  let component: TorrentContentComponent;
  let fixture: ComponentFixture<TorrentContentComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule(appConfig).compileComponents();

    fixture = TestBed.createComponent(TorrentContentComponent);
    component = fixture.componentInstance;
    const date = new Date().toISOString();
    const infoHash = "aaaaaaaaaaaaaaaaaaaa";
    component.torrentContent = {
      id: "test",
      infoHash,
      title: "Test",
      torrent: {
        name: "Test",
        infoHash,
        size: 10,
        filesStatus: "no_info",
        hasFilesInfo: false,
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
    fixture.detectChanges();
  });

  it("should create", () => {
    expect(component).toBeTruthy();
  });

  it("updates seeders, leechers, and peersUpdatedAt when refreshPeers succeeds", () => {
    const graphQL = fixture.debugElement.injector.get(GraphQLService);
    const updatedAt = "2026-12-02T05:00:00Z";
    const refreshSpy = spyOn(graphQL, "torrentRefreshPeers").and.returnValue(
      of({
        items: [
          {
            infoHash: component.torrentContent.infoHash,
            seeders: 99,
            leechers: 12,
            peersUpdatedAt: updatedAt,
          },
        ],
      }),
    );

    component.refreshPeers();

    expect(refreshSpy).toHaveBeenCalledWith({
      infoHashes: [component.torrentContent.infoHash],
    });
    expect(component.torrentContent.seeders).toBe(99);
    expect(component.torrentContent.leechers).toBe(12);
    expect(component.torrentContent.peersUpdatedAt).toBe(updatedAt);
  });
});
