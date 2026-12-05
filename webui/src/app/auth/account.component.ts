import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  inject,
  OnDestroy,
  OnInit,
} from "@angular/core";
import { AbstractControl, FormControl, Validators } from "@angular/forms";
import { Clipboard } from "@angular/cdk/clipboard";
import { Router } from "@angular/router";
import { catchError, EMPTY, Subscription } from "rxjs";
import { AppModule } from "../app.module";
import * as generated from "../graphql/generated";
import { GraphQLService } from "../graphql/graphql.service";
import { TimeAgoPipe } from "../pipes/time-ago.pipe";
import { AuthService } from "./auth.service";
import { LoginComponent } from "./login.component";

const requiredValidator = (control: AbstractControl) =>
  Validators.required(control);

@Component({
  selector: "app-account",
  standalone: true,
  imports: [AppModule, TimeAgoPipe, LoginComponent],
  templateUrl: "./account.component.html",
  styleUrl: "./account.component.scss",
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AccountComponent implements OnInit, OnDestroy {
  auth = inject(AuthService);
  private graphql = inject(GraphQLService);
  private clipboard = inject(Clipboard);
  private router = inject(Router);
  private cdr = inject(ChangeDetectorRef);
  private sub?: Subscription;

  apiKeys: generated.AuthApiKeyFieldsFragment[] = [];
  users: generated.AuthUserFieldsFragment[] = [];

  newKeyName = new FormControl("", {
    nonNullable: true,
    validators: [requiredValidator, Validators.maxLength(100)],
  });
  newKeyRole = new FormControl<generated.AuthRole>("read_only", {
    nonNullable: true,
  });
  newlyCreatedToken?: string;
  copiedToken = false;
  apiKeyError?: string;

  currentPassword = new FormControl("", {
    nonNullable: true,
    validators: [requiredValidator],
  });
  newPassword = new FormControl("", {
    nonNullable: true,
    validators: [requiredValidator, Validators.minLength(8)],
  });
  confirmNewPassword = new FormControl("", {
    nonNullable: true,
    validators: [requiredValidator],
  });
  passwordMessage?: string;
  passwordError?: string;

  newUsername = new FormControl("", {
    nonNullable: true,
    validators: [requiredValidator, Validators.maxLength(64)],
  });
  newUserPassword = new FormControl("", {
    nonNullable: true,
    validators: [requiredValidator, Validators.minLength(8)],
  });
  newUserRole = new FormControl<generated.AuthRole>("read_only", {
    nonNullable: true,
  });
  userError?: string;

  ngOnInit(): void {
    this.auth.load();
    this.sub = this.auth.state$.subscribe((st) => {
      if (st.enabled && st.authenticated) {
        if (st.user || st.role === "admin") {
          this.loadAPIKeys();
        }
        if (st.role === "admin") {
          this.loadUsers();
        }
      }
      this.cdr.markForCheck();
    });
  }

  ngOnDestroy(): void {
    this.sub?.unsubscribe();
  }

  get availableKeyRoles(): generated.AuthRole[] {
    return this.auth.isAdmin ? ["read_only", "admin"] : ["read_only"];
  }

  get availableUserRoles(): generated.AuthRole[] {
    return ["read_only", "admin"];
  }

  get canChangePassword(): boolean {
    return (
      this.currentPassword.valid &&
      this.newPassword.valid &&
      this.newPassword.value === this.confirmNewPassword.value
    );
  }

  loadAPIKeys(): void {
    this.graphql
      .authAPIKeys(this.auth.isAdmin)
      .pipe(catchError(() => EMPTY))
      .subscribe((keys) => {
        this.apiKeys = keys;
        this.cdr.markForCheck();
      });
  }

  loadUsers(): void {
    if (!this.auth.isAdmin) {
      return;
    }
    this.graphql
      .authUsers()
      .pipe(catchError(() => EMPTY))
      .subscribe((users) => {
        this.users = users;
        this.cdr.markForCheck();
      });
  }

  createAPIKey(): void {
    if (this.newKeyName.invalid) {
      return;
    }
    this.apiKeyError = undefined;
    this.newlyCreatedToken = undefined;

    this.graphql
      .authCreateAPIKey({
        name: this.newKeyName.value.trim(),
        role: this.auth.isAdmin ? this.newKeyRole.value : "read_only",
      })
      .pipe(
        catchError((err: Error) => {
          this.apiKeyError = err.message;
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe((res) => {
        this.newlyCreatedToken = res.token;
        this.newKeyName.setValue("");
        this.apiKeys = [res.apiKey, ...this.apiKeys];
        this.cdr.markForCheck();
      });
  }

  deleteAPIKey(id: string): void {
    this.apiKeyError = undefined;
    this.graphql
      .authDeleteAPIKey(id)
      .pipe(
        catchError((err: Error) => {
          this.apiKeyError = err.message;
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe(() => {
        this.apiKeys = this.apiKeys.filter((k) => k.id !== id);
        this.cdr.markForCheck();
      });
  }

  copyToken(): void {
    if (!this.newlyCreatedToken) {
      return;
    }
    this.clipboard.copy(this.newlyCreatedToken);
    this.copiedToken = true;
    this.cdr.markForCheck();
    setTimeout(() => {
      this.copiedToken = false;
      this.cdr.markForCheck();
    }, 2000);
  }

  changePassword(): void {
    if (!this.canChangePassword) {
      return;
    }
    this.passwordError = undefined;
    this.passwordMessage = undefined;

    this.graphql
      .authChangePassword(this.currentPassword.value, this.newPassword.value)
      .pipe(
        catchError((err: Error) => {
          this.passwordError = err.message;
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe(() => {
        this.currentPassword.setValue("");
        this.newPassword.setValue("");
        this.confirmNewPassword.setValue("");
        this.passwordMessage = "ok";
        this.cdr.markForCheck();
      });
  }

  createUser(): void {
    if (this.newUsername.invalid || this.newUserPassword.invalid) {
      return;
    }
    this.userError = undefined;

    this.graphql
      .authCreateUser({
        username: this.newUsername.value.trim(),
        password: this.newUserPassword.value,
        role: this.newUserRole.value,
      })
      .pipe(
        catchError((err: Error) => {
          this.userError = err.message;
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe((created) => {
        this.newUsername.setValue("");
        this.newUserPassword.setValue("");
        this.users = [...this.users, created];
        this.cdr.markForCheck();
      });
  }

  toggleUserRole(user: generated.AuthUserFieldsFragment): void {
    this.userError = undefined;
    const nextRole: generated.AuthRole =
      user.role === "admin" ? "read_only" : "admin";
    this.graphql
      .authUpdateUser({ id: user.id, role: nextRole })
      .pipe(
        catchError((err: Error) => {
          this.userError = err.message;
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe((updated) => {
        this.users = this.users.map((u) => (u.id === updated.id ? updated : u));
        this.cdr.markForCheck();
      });
  }

  toggleUserEnabled(user: generated.AuthUserFieldsFragment): void {
    this.userError = undefined;
    this.graphql
      .authUpdateUser({ id: user.id, enabled: !user.enabled })
      .pipe(
        catchError((err: Error) => {
          this.userError = err.message;
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe((updated) => {
        this.users = this.users.map((u) => (u.id === updated.id ? updated : u));
        this.cdr.markForCheck();
      });
  }

  deleteUser(user: generated.AuthUserFieldsFragment): void {
    this.userError = undefined;
    this.graphql
      .authDeleteUser(user.id)
      .pipe(
        catchError((err: Error) => {
          this.userError = err.message;
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe(() => {
        this.users = this.users.filter((u) => u.id !== user.id);
        this.loadAPIKeys();
        this.cdr.markForCheck();
      });
  }

  signOut(): void {
    this.auth.logout().subscribe(() => {
      void this.router.navigateByUrl("/torrents");
    });
  }
}
