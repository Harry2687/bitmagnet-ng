import { ComponentFixture, TestBed, waitForAsync } from "@angular/core/testing";
import { MAT_DIALOG_DATA, MatDialogRef } from "@angular/material/dialog";
import { of } from "rxjs";
import { appConfig } from "../app.config";
import * as generated from "../graphql/generated";
import { GraphQLService } from "../graphql/graphql.service";
import {
  SavedSearchDialogComponent,
  SavedSearchDialogData,
} from "./saved-search-dialog.component";
import {
  defaultOrderBy,
  inactiveFacet,
  TorrentSearchControls,
} from "./torrents-search.controller";

const baseControls: TorrentSearchControls = {
  limit: 20,
  page: 1,
  queryString: "ubuntu",
  contentType: "software",
  orderBy: defaultOrderBy,
  facets: {
    genre: inactiveFacet,
    language: inactiveFacet,
    fileType: inactiveFacet,
    torrentSource: inactiveFacet,
    torrentTag: inactiveFacet,
    videoResolution: inactiveFacet,
    videoSource: inactiveFacet,
  },
};

describe("SavedSearchDialogComponent", () => {
  let component: SavedSearchDialogComponent;
  let fixture: ComponentFixture<SavedSearchDialogComponent>;
  let closeSpy: jasmine.Spy;

  const createdSample: generated.SavedSearchFieldsFragment = {
    id: "ss-1",
    name: "Ubuntu Software",
    slug: "ubuntu-software",
    feedEnabled: true,
    feedLimit: 25,
    createdAt: "2026-12-02T00:00:00Z",
    updatedAt: "2026-12-02T00:00:00Z",
    queryParams: {
      queryString: "ubuntu",
      contentType: "software",
      facets: {},
    },
  };

  beforeEach(waitForAsync(async () => {
    closeSpy = jasmine.createSpy("close");

    const dialogData: SavedSearchDialogData = {
      mode: "create",
      currentControls: baseControls,
    };

    await TestBed.configureTestingModule({
      providers: [
        ...appConfig.providers,
        { provide: MatDialogRef, useValue: { close: closeSpy } },
        { provide: MAT_DIALOG_DATA, useValue: dialogData },
      ],
    }).compileComponents();
  }));

  beforeEach(() => {
    fixture = TestBed.createComponent(SavedSearchDialogComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it("auto-suggests name and slug from current search and creates saved search", () => {
    expect(component.nameControl.value).toEqual("ubuntu - software");
    expect(component.slugControl.value).toEqual("ubuntu-software");

    const gql = fixture.debugElement.injector.get(GraphQLService);
    const createSpy = spyOn(gql, "savedSearchCreate").and.returnValue(
      of(createdSample),
    );

    component.nameControl.setValue("Ubuntu Software");
    component.feedEnabledControl.setValue(true);
    component.feedLimitControl.setValue(25);
    component.submit();

    expect(createSpy).toHaveBeenCalledWith(
      jasmine.objectContaining({
        name: "Ubuntu Software",
        slug: "ubuntu-software",
        feedEnabled: true,
        feedLimit: 25,
      }),
    );
    expect(closeSpy).toHaveBeenCalledWith(createdSample);
  });
});
