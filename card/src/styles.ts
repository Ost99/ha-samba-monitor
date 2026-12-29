import { css } from 'lit'

export const styles = css`
  :host {
    display: block;
    container-type: inline-size;
    color: var(--primary-text-color, #202c38);
    --muted: var(--secondary-text-color, #5b6875);
    --line: var(--divider-color, #dfe5eb);
    --teal: color-mix(in srgb, #00b89e 48%, currentColor);
    --blue: color-mix(in srgb, #488bff 70%, currentColor);
    --orange: color-mix(in srgb, #eb8800 50%, currentColor);
    --violet: color-mix(in srgb, #9062f8 56%, currentColor);
    --tint: color-mix(in srgb, currentColor 4%, transparent);
  }
  * {
    box-sizing: border-box;
  }
  ha-card {
    display: block;
    overflow: hidden;
  }
  article {
    padding: 18px;
    font: 400 14px/1.4 var(--ha-font-family-body, Roboto, sans-serif);
    font-variant-numeric: tabular-nums;
    overflow-wrap: anywhere;
  }
  header {
    margin-bottom: 16px;
  }
  h2 {
    margin: 0;
    font-size: 19px;
    line-height: 1.3;
    font-weight: 600;
  }
  .title {
    flex: 1;
    min-width: 115px;
  }
  small,
  .caption,
  p {
    display: block;
    color: var(--muted);
    font-size: 12px;
  }
  small {
    margin-top: 3px;
  }
  p {
    text-align: center;
    margin: 18px 0 0;
    font-size: 14px;
  }
  .notice {
    color: var(--orange);
    text-align: left;
  }
  i {
    display: inline-block;
    height: 7px;
    width: 7px;
    border-radius: 50%;
    margin-right: 5px;
    background: #dc9134;
  }
  i.live {
    background: #0aa994;
  }
  .line,
  .flow {
    display: flex;
    align-items: center;
    gap: 7px;
    flex-wrap: wrap;
  }
  .push {
    flex: 1;
  }
  ha-icon {
    --mdc-icon-size: 18px;
    flex: none;
    color: var(--muted);
  }
  .server-icon {
    display: grid;
    place-items: center;
    background: var(--tint);
    border-radius: 12px;
    width: 42px;
    height: 42px;
    margin-right: 4px;
  }
  .server-icon ha-icon {
    --mdc-icon-size: 24px;
    color: inherit;
  }
  .tag {
    padding: 4px 9px;
    border-radius: 20px;
    background: color-mix(in srgb, currentColor 10%, transparent);
  }
  .tag,
  .status {
    font-size: 12px;
    font-weight: 600;
  }
  .amber,
  .writing strong,
  .files_open,
  .unknown {
    color: var(--orange);
  }
  .purple,
  .backup > .line ha-icon {
    color: var(--violet);
  }
  .transferring,
  .in ha-icon {
    color: var(--teal);
  }
  .recently_active,
  .out ha-icon {
    color: var(--blue);
  }
  .stats,
  .rates {
    display: grid;
    align-items: start;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 8px;
  }
  .stats {
    text-align: center;
    border-top: 1px solid var(--line);
    padding: 15px 0;
  }
  .stats > div + div {
    border-left: 1px solid var(--line);
  }
  strong {
    display: block;
    font-size: 19px;
    font-weight: 600;
    line-height: 1.2;
  }
  .band {
    background: var(--tint);
    border-radius: 12px;
    padding: 12px;
  }
  .rates {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .flow {
    flex-wrap: nowrap;
    justify-content: center;
  }
  .flow ha-icon {
    --mdc-icon-size: 23px;
  }
  .range {
    text-align: right;
    margin-top: 10px;
  }
  .flow small {
    margin: 0 0 3px;
  }
  .flow strong {
    font-size: 16px;
  }
  mini-graph-card {
    display: block;
    margin-top: 10px;
    --ha-card-box-shadow: none;
    --ha-card-border-width: 0;
    --ha-card-background: transparent;
  }
  .last {
    text-align: right;
    margin: 7px 2px 14px;
  }
  .backup {
    padding: 12px;
    background: color-mix(in srgb, #9062f8 8%, transparent);
    border-radius: 12px;
  }
  .backup details {
    margin-top: 8px;
    font-size: 12px;
  }
  .caption {
    margin: 18px 0 6px;
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 1.2px;
    text-transform: uppercase;
  }
  summary {
    cursor: pointer;
    border-radius: 4px;
  }
  summary:focus-visible {
    outline: 2px solid var(--primary-color, #488bff);
    outline-offset: 2px;
  }
  .session,
  .other {
    border-top: 1px solid var(--line);
  }
  .session > summary,
  .other > summary {
    padding: 11px 0;
  }
  .session > summary {
    display: block;
    list-style: none;
  }
  .session > summary::-webkit-details-marker {
    display: none;
  }
  .session[open] > summary ha-icon:last-child {
    transform: rotate(180deg);
  }
  .session-body {
    padding: 0 0 10px;
    font-size: 13px;
  }
  .session-body > .line {
    gap: 16px;
    font-weight: 500;
  }
  .file {
    border-left: 3px solid var(--line);
    padding: 7px 9px;
    margin-top: 8px;
    background: var(--tint);
    border-radius: 3px 8px 8px 3px;
  }
  .file.marked {
    border-color: var(--violet);
  }
  .filename {
    flex: 1 1 110px;
  }
  .file .tag {
    font-size: 11px;
  }
  @container (max-width:380px) {
    article {
      padding: 13px;
    }
    .stats {
      gap: 4px;
    }
    .stats small {
      font-size: 11px;
      line-height: 1.2;
    }
    .band {
      padding: 10px 6px;
    }
    .flow {
      gap: 3px;
    }
    .flow strong {
      font-size: 14px;
    }
    .flow ha-icon {
      --mdc-icon-size: 18px;
    }
    .server-icon {
      display: none;
    }
    .line {
      gap: 5px;
    }
  }
`
