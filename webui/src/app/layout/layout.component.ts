import { Component, inject, OnInit } from "@angular/core";
import { Router } from "@angular/router";
import { Title } from "@angular/platform-browser";
import { AuthService } from "../auth/auth.service";
import { ThemeManager } from "../themes/theme-manager.service";
import { VersionComponent } from "../version/version.component";
import { TranslateManager } from "../i18n/translate-manager.service";
import { HealthModule } from "../health/health.module";
import { HealthService } from "../health/health.service";
import { ThemeEmitterComponent } from "../themes/theme-emitter.component";
import { AppModule } from "../app.module";
import { BreakpointsService } from "./breakpoints.service";

@Component({
  selector: "app-layout",
  templateUrl: "./layout.component.html",
  styleUrl: "./layout.component.scss",
  standalone: true,
  imports: [AppModule, HealthModule, ThemeEmitterComponent, VersionComponent],
})
export class LayoutComponent implements OnInit {
  auth = inject(AuthService);
  themeManager = inject(ThemeManager);
  translateManager = inject(TranslateManager);
  breakpoints = inject(BreakpointsService);
  title = inject(Title);
  router = inject(Router);
  health = inject(HealthService);

  ngOnInit(): void {
    this.auth.load();
  }

  signOut(): void {
    this.auth.logout().subscribe(() => {
      void this.router.navigateByUrl("/torrents");
    });
  }
}
