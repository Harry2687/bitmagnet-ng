import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  inject,
  OnDestroy,
  OnInit,
} from "@angular/core";
import {
  AbstractControl,
  FormControl,
  FormGroup,
  Validators,
} from "@angular/forms";
import { Router } from "@angular/router";
import { catchError, EMPTY, Subscription } from "rxjs";
import { AppModule } from "../app.module";
import { AuthService } from "./auth.service";

const requiredValidator = (control: AbstractControl) =>
  Validators.required(control);

@Component({
  selector: "app-login",
  standalone: true,
  imports: [AppModule],
  templateUrl: "./login.component.html",
  styleUrl: "./login.component.scss",
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LoginComponent implements OnInit, OnDestroy {
  auth = inject(AuthService);
  private router = inject(Router);
  private cdr = inject(ChangeDetectorRef);
  private sub?: Subscription;

  usernameControl = new FormControl("", {
    nonNullable: true,
    validators: [requiredValidator],
  });
  passwordControl = new FormControl("", {
    nonNullable: true,
    validators: [requiredValidator],
  });
  confirmPasswordControl = new FormControl("", {
    nonNullable: true,
  });
  form = new FormGroup({
    username: this.usernameControl,
    password: this.passwordControl,
    confirmPassword: this.confirmPasswordControl,
  });

  submitting = false;
  errorMessage?: string;

  ngOnInit(): void {
    this.auth.load();
    this.sub = this.auth.state$.subscribe(() => {
      this.cdr.markForCheck();
    });
  }

  ngOnDestroy(): void {
    this.sub?.unsubscribe();
  }

  get isInitialSetup(): boolean {
    const s = this.auth.state;
    return s.enabled && s.loaded && !s.hasUsers;
  }

  get canSubmit(): boolean {
    if (
      this.submitting ||
      this.usernameControl.invalid ||
      this.passwordControl.invalid
    ) {
      return false;
    }
    if (this.isInitialSetup) {
      return (
        this.passwordControl.value.length >= 8 &&
        this.passwordControl.value === this.confirmPasswordControl.value
      );
    }
    return true;
  }

  submit(): void {
    if (!this.canSubmit) {
      return;
    }
    this.submitting = true;
    this.errorMessage = undefined;

    const username = this.usernameControl.value.trim();
    const password = this.passwordControl.value;

    const op$ = this.isInitialSetup
      ? this.auth.setupInitialAdmin(username, password)
      : this.auth.login(username, password);

    op$
      .pipe(
        catchError((err: Error) => {
          this.submitting = false;
          this.errorMessage = err.message;
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe(() => {
        this.submitting = false;
        this.cdr.markForCheck();
        if (this.router.url.startsWith("/login")) {
          void this.router.navigateByUrl("/torrents");
        }
      });
  }
}
