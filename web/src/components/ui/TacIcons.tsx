import React from 'react';

export interface TacIconProps {
  className?: string;
  style?: React.CSSProperties;
}

/**
 * AWACS / WSO tactical comms headset (replaces cartoon robot icon).
 */
export const CopilotIcon: React.FC<TacIconProps> = ({ className = 'w-4 h-4', style }) => (
  <svg
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    strokeWidth="1.9"
    strokeLinecap="round"
    strokeLinejoin="round"
    className={className}
    style={style}
    aria-hidden="true"
  >
    {/* Headband */}
    <path d="M4.5 13v-1.2a7.5 7.5 0 0 1 15 0V13" />
    {/* Earcups */}
    <rect x="3" y="12" width="3.5" height="6" rx="1.2" />
    <rect x="17.5" y="12" width="3.5" height="6" rx="1.2" />
    {/* Boom mic */}
    <path d="M6.5 17.5L10.2 20h2.8" />
    <circle cx="13.8" cy="20" r="1" fill="currentColor" stroke="none" />
    {/* Subtle comms wave arc */}
    <path d="M10 9.6a3.2 3.2 0 0 1 4 0" />
  </svg>
);

/**
 * Hexagonal avionics tactical-intel core (replaces fairy sparkle stars).
 */
export const TacIntelIcon: React.FC<TacIconProps> = ({ className = 'w-4 h-4', style }) => (
  <svg
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    strokeWidth="1.9"
    strokeLinecap="round"
    strokeLinejoin="round"
    className={className}
    style={style}
    aria-hidden="true"
  >
    {/* Outer hex */}
    <polygon points="12 2.8 20 7.4 20 16.6 12 21.2 4 16.6 4 7.4" />
    {/* Cardinal micro-ticks */}
    <line x1="12" y1="6.4" x2="12" y2="8.8" />
    <line x1="12" y1="15.2" x2="12" y2="17.6" />
    <line x1="7.2" y1="12" x2="9.3" y2="12" />
    <line x1="14.7" y1="12" x2="16.8" y2="12" />
    {/* Center target core */}
    <circle cx="12" cy="12" r="1.6" fill="currentColor" stroke="none" />
  </svg>
);

/**
 * Bi-directional protocol bridge icon for MCP server & connections.
 */
export const McpLinkIcon: React.FC<TacIconProps> = ({ className = 'w-4 h-4', style }) => (
  <svg
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    strokeWidth="1.9"
    strokeLinecap="round"
    strokeLinejoin="round"
    className={className}
    style={style}
    aria-hidden="true"
  >
    {/* Left hex/terminal node */}
    <polygon points="6.2 6.8 9.6 8.8 9.6 15.2 6.2 17.2 2.8 15.2 2.8 8.8" />
    {/* Right hex/terminal node */}
    <polygon points="17.8 6.8 21.2 8.8 21.2 15.2 17.8 17.2 14.4 15.2 14.4 8.8" />
    {/* Bi-directional central bridge */}
    <line x1="9.6" y1="10.4" x2="14.4" y2="10.4" />
    <line x1="9.6" y1="13.6" x2="14.4" y2="13.6" />
    {/* Accent node cores */}
    <circle cx="6.2" cy="12" r="1.2" fill="currentColor" stroke="none" />
    <circle cx="17.8" cy="12" r="1.2" fill="currentColor" stroke="none" />
  </svg>
);
