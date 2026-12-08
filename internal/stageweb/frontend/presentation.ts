import { createContext } from 'react';
import type { VisualizerMode } from '../src/types';

export const StagePresentationContext = createContext<((mode: VisualizerMode) => void) | null>(null);
