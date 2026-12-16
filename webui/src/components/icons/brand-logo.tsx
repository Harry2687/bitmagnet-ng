import { useId, type SVGProps } from "react";

export function BrandLogo(props: SVGProps<SVGSVGElement>) {
  const uid = useId().replaceAll(":", "");
  const northId = `bm-north-${uid}`;
  const southId = `bm-south-${uid}`;

  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 64 64"
      fill="none"
      aria-hidden="true"
      {...props}
    >
      <defs>
        <linearGradient
          id={northId}
          x1="12"
          y1="12"
          x2="36"
          y2="52"
          gradientUnits="userSpaceOnUse"
        >
          <stop offset="0%" stopColor="#fb7185" />
          <stop offset="100%" stopColor="#e11d48" />
        </linearGradient>
        <linearGradient
          id={southId}
          x1="28"
          y1="12"
          x2="52"
          y2="52"
          gradientUnits="userSpaceOnUse"
        >
          <stop offset="0%" stopColor="#38bdf8" />
          <stop offset="100%" stopColor="#2563eb" />
        </linearGradient>
      </defs>
      <path
        d="M17.5 16v19.5c0 8.008 6.492 14.5 14.5 14.5"
        stroke={`url(#${northId})`}
        strokeWidth="10"
        strokeLinecap="butt"
      />
      <path
        d="M32 50c8.008 0 14.5-6.492 14.5-14.5V16"
        stroke={`url(#${southId})`}
        strokeWidth="10"
        strokeLinecap="butt"
      />
      <rect
        x="12.5"
        y="9.5"
        width="10"
        height="7"
        rx="1.6"
        fill="#e2e8f0"
        stroke="#475569"
        strokeWidth="1.2"
      />
      <rect
        x="41.5"
        y="9.5"
        width="10"
        height="7"
        rx="1.6"
        fill="#e2e8f0"
        stroke="#475569"
        strokeWidth="1.2"
      />
      <path d="M32 9 L37 14 L32 19 L27 14 Z" fill="#f59e0b" />
    </svg>
  );
}
