import { Component, OnInit, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import { AuthService } from '../../core/services/auth.service';
import { ThemeService } from '../../core/services/theme.service';

@Component({
  selector: 'app-login',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './login.component.html',
  styleUrl: './login.component.css'
})
export class LoginComponent implements OnInit {
  private readonly auth = inject(AuthService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  readonly themeService = inject(ThemeService);

  readonly mode = signal<'login' | 'register'>('login');
  readonly isLoading = signal<boolean>(false);
  readonly errorMessage = signal<string | null>(null);

  name = '';
  email = '';
  password = '';

  ngOnInit(): void {
    if (this.route.snapshot.routeConfig?.path === 'register') {
      this.mode.set('register');
    }
    if (this.auth.isAuthenticated()) {
      this.router.navigate(['/overview']);
    }
  }

  switchMode(next: 'login' | 'register'): void {
    this.mode.set(next);
    this.errorMessage.set(null);
  }

  submit(): void {
    this.errorMessage.set(null);
    this.isLoading.set(true);

    const obs =
      this.mode() === 'login'
        ? this.auth.login(this.email, this.password)
        : this.auth.register(this.name, this.email, this.password);

    obs.subscribe({
      next: () => {
        this.isLoading.set(false);
        this.router.navigate(['/overview']);
      },
      error: (err) => {
        this.isLoading.set(false);
        this.errorMessage.set(err?.error?.error || 'Authentication failed');
      }
    });
  }
}
