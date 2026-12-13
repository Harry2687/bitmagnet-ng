import { waitForAsync, ComponentFixture, TestBed } from "@angular/core/testing";

import { appConfig } from "../../app.config";
import { FeedsDashboardComponent } from "./feeds-dashboard.component";

describe("FeedsDashboardComponent", () => {
  let component: FeedsDashboardComponent;
  let fixture: ComponentFixture<FeedsDashboardComponent>;

  beforeEach(waitForAsync(async () => {
    await TestBed.configureTestingModule(appConfig).compileComponents();
  }));

  beforeEach(() => {
    fixture = TestBed.createComponent(FeedsDashboardComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it("should compile", () => {
    expect(component).toBeTruthy();
  });
});
