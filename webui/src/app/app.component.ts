import { CommonModule } from "@angular/common";
import { Component, inject, OnInit } from "@angular/core";
import { MatProgressBarModule } from "@angular/material/progress-bar";
import { RouterOutlet } from "@angular/router";
import { MatIconRegistry } from "@angular/material/icon";
import { DomSanitizer } from "@angular/platform-browser";
import { AuthService } from "./auth/auth.service";
import { LoginComponent } from "./auth/login.component";
import { LayoutComponent } from "./layout/layout.component";
import { initializeIcons } from "./app.icons";

@Component({
  selector: "app-root",
  standalone: true,
  imports: [
    CommonModule,
    MatProgressBarModule,
    RouterOutlet,
    LayoutComponent,
    LoginComponent,
  ],
  templateUrl: "./app.component.html",
  styleUrl: "./app.component.scss",
})
export class AppComponent implements OnInit {
  title = "bitmagnet-ng";
  auth = inject(AuthService);

  constructor(iconRegistry: MatIconRegistry, domSanitizer: DomSanitizer) {
    initializeIcons(iconRegistry, domSanitizer);
  }

  ngOnInit(): void {
    this.auth.load();
  }
}
