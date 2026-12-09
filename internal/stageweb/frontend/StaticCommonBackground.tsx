import React from 'react';
import type { VisualizerBackgroundConfig } from '../src/components/visualizer/backgrounds/definition';

const shapes = [
  'radial-gradient(circle at 12% 24%, transparent 0 37px, currentColor 38px 39px, transparent 40px)',
  'linear-gradient(currentColor, currentColor) 84% 19% / 46px 46px no-repeat',
  'radial-gradient(circle at 74% 81%, currentColor 0 27px, transparent 28px)',
  'conic-gradient(from 150deg at 50% 4%, currentColor 0 60deg, transparent 60deg) 22% 76% / 72px 62px no-repeat',
].join(',');

export default function StaticCommonBackground({config, color}: {
  config: VisualizerBackgroundConfig['common'];
  color: string;
}) {
  return <div aria-hidden="true" className="absolute inset-0 pointer-events-none">
    {!config?.disableGeometricBackground &&
      <div data-common-shapes className="absolute inset-0" style={{color, background: shapes, opacity: .16}} />}
    {!config?.disableVignette &&
      <div className="absolute inset-0" style={{background: 'radial-gradient(circle, transparent 40%, rgba(0,0,0,0.6) 100%)'}} />}
  </div>;
}
