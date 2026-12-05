import { Component, inject } from "@angular/core";
import { BreakpointsService } from "../layout/breakpoints.service";
import { AppModule } from "../app.module";

@Component({
  selector: "app-dashboard",
  standalone: true,
  imports: [AppModule],
  templateUrl: "./dashboard.component.html",
  styleUrl: "./dashboard.component.scss",
})
export class DashboardComponent {
  breakpoints = inject(BreakpointsService);
}
