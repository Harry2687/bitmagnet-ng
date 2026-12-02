import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  inject,
  OnInit,
} from "@angular/core";
import { AbstractControl, FormControl, Validators } from "@angular/forms";
import { Clipboard } from "@angular/cdk/clipboard";
import { MAT_DIALOG_DATA, MatDialogRef } from "@angular/material/dialog";
import { catchError, EMPTY } from "rxjs";
import { AppModule } from "../app.module";
import * as generated from "../graphql/generated";
import { GraphQLService } from "../graphql/graphql.service";
import { TorrentSearchControls } from "./torrents-search.controller";
import {
  buildFeedUrl,
  controlsToSavedSearchParams,
  slugifySavedSearchName,
  suggestSavedSearchName,
} from "./saved-search.utils";

export type SavedSearchDialogData = {
  mode: "create" | "edit";
  currentControls: TorrentSearchControls;
  savedSearch?: generated.SavedSearchFieldsFragment;
};

const SLUG_PATTERN = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const requiredValidator = (control: AbstractControl) =>
  Validators.required(control);

@Component({
  selector: "app-saved-search-dialog",
  standalone: true,
  imports: [AppModule],
  templateUrl: "./saved-search-dialog.component.html",
  styleUrl: "./saved-search-dialog.component.scss",
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SavedSearchDialogComponent implements OnInit {
  readonly dialogRef = inject(
    MatDialogRef<
      SavedSearchDialogComponent,
      generated.SavedSearchFieldsFragment | undefined
    >,
  );
  readonly data = inject<SavedSearchDialogData>(MAT_DIALOG_DATA);
  private graphql = inject(GraphQLService);
  private clipboard = inject(Clipboard);
  private cdr = inject(ChangeDetectorRef);

  nameControl = new FormControl("", {
    nonNullable: true,
    validators: [requiredValidator, Validators.maxLength(120)],
  });
  slugControl = new FormControl("", {
    nonNullable: true,
    validators: [
      requiredValidator,
      Validators.maxLength(80),
      Validators.pattern(SLUG_PATTERN),
    ],
  });
  feedEnabledControl = new FormControl(false, { nonNullable: true });
  feedLimitControl = new FormControl(50, {
    nonNullable: true,
    validators: [requiredValidator, Validators.min(1), Validators.max(200)],
  });
  replaceFiltersControl = new FormControl(false, { nonNullable: true });

  private slugManuallyEdited = false;

  submitting = false;
  copiedFeedUrl = false;
  errorMessage?: string;

  ngOnInit(): void {
    if (this.data.mode === "edit" && this.data.savedSearch) {
      this.nameControl.setValue(this.data.savedSearch.name);
      this.slugControl.setValue(this.data.savedSearch.slug);
      this.feedEnabledControl.setValue(this.data.savedSearch.feedEnabled);
      this.feedLimitControl.setValue(this.data.savedSearch.feedLimit);
      this.slugManuallyEdited = true;
    } else {
      const suggested = suggestSavedSearchName(this.data.currentControls);
      if (suggested) {
        this.nameControl.setValue(suggested);
        this.slugControl.setValue(slugifySavedSearchName(suggested));
      }
    }

    this.nameControl.valueChanges.subscribe((value) => {
      if (!this.slugManuallyEdited) {
        this.slugControl.setValue(slugifySavedSearchName(value), {
          emitEvent: false,
        });
      }
    });
  }

  onSlugInput(): void {
    this.slugManuallyEdited = true;
  }

  get previewFeedUrl(): string {
    const slug = this.slugControl.value.trim();
    return slug ? buildFeedUrl(slug) : "";
  }

  get canSubmit(): boolean {
    if (this.submitting || this.nameControl.invalid) {
      return false;
    }
    if (this.feedEnabledControl.value) {
      return this.slugControl.valid && this.feedLimitControl.valid;
    }
    return this.slugControl.value.trim() === "" || this.slugControl.valid;
  }

  copyFeedUrl(): void {
    const url = this.previewFeedUrl;
    if (!url) {
      return;
    }
    this.clipboard.copy(url);
    this.copiedFeedUrl = true;
    this.cdr.markForCheck();
    setTimeout(() => {
      this.copiedFeedUrl = false;
      this.cdr.markForCheck();
    }, 2000);
  }

  submit(): void {
    if (!this.canSubmit) {
      return;
    }
    this.submitting = true;
    this.errorMessage = undefined;

    const name = this.nameControl.value.trim();
    const slug =
      this.slugControl.value.trim() || slugifySavedSearchName(name) || "feed";
    const feedEnabled = this.feedEnabledControl.value;
    const feedLimit = Number(this.feedLimitControl.value) || 50;

    if (this.data.mode === "edit" && this.data.savedSearch) {
      this.graphql
        .savedSearchUpdate({
          id: this.data.savedSearch.id,
          name,
          slug,
          feedEnabled,
          feedLimit,
          queryParams: this.replaceFiltersControl.value
            ? controlsToSavedSearchParams(this.data.currentControls)
            : undefined,
        })
        .pipe(
          catchError((err: Error) => {
            this.submitting = false;
            this.errorMessage = err.message;
            this.cdr.markForCheck();
            return EMPTY;
          }),
        )
        .subscribe((updated) => {
          this.submitting = false;
          this.dialogRef.close(updated);
        });
      return;
    }

    this.graphql
      .savedSearchCreate({
        name,
        slug,
        feedEnabled,
        feedLimit,
        queryParams: controlsToSavedSearchParams(this.data.currentControls),
      })
      .pipe(
        catchError((err: Error) => {
          this.submitting = false;
          this.errorMessage = err.message;
          return EMPTY;
        }),
      )
      .subscribe((created) => {
        this.submitting = false;
        this.dialogRef.close(created);
      });
  }
}
