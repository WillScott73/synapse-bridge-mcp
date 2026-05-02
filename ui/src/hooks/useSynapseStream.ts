import { useEffect, useState, useCallback, useRef } from 'react';

export const useSynapseStream = (onEvent: (event: any) => void) => {
  const [isLive, setIsLive] = useState(false);
  const reconnectTimeout = useRef<number | null>(null);
  const backoff = useRef(1000);
  const eventSourceRef = useRef<EventSource | null>(null);
  const isMountedRef = useRef(true);

  const connect = useCallback(() => {
    if (!isMountedRef.current) {
      return null;
    }

    if (eventSourceRef.current) {
      eventSourceRef.current.close();
      eventSourceRef.current = null;
    }

    console.log('Connecting to Synapse Stream...');
    const eventSource = new EventSource('/api/stream');
    eventSourceRef.current = eventSource;

    eventSource.onopen = () => {
      console.log('Synapse Stream Connected');
      setIsLive(true);
      backoff.current = 1000; // Reset backoff
    };

    eventSource.onmessage = (e) => {
      try {
        const data = JSON.parse(e.data);
        if (data.type !== 'connected') {
          onEvent(data);
        }
      } catch (err) {
        console.error('Failed to parse SSE message:', err);
      }
    };

    eventSource.onerror = (err) => {
      console.error('Synapse Stream Error:', err);
      setIsLive(false);
      eventSource.close();
      if (eventSourceRef.current === eventSource) {
        eventSourceRef.current = null;
      }

      // Exponential backoff
      const delay = backoff.current;
      backoff.current = Math.min(delay * 2, 30000); // Max 30s
      console.log(`Reconnecting in ${delay}ms...`);

      if (isMountedRef.current) {
        reconnectTimeout.current = window.setTimeout(() => {
          connect();
        }, delay);
      }
    };

    return eventSource;
  }, [onEvent]);

  useEffect(() => {
    isMountedRef.current = true;
    const es = connect();
    return () => {
      isMountedRef.current = false;
      es?.close();
      if (eventSourceRef.current) {
        eventSourceRef.current.close();
        eventSourceRef.current = null;
      }
      if (reconnectTimeout.current) clearTimeout(reconnectTimeout.current);
    };
  }, [connect]);

  return { isLive };
};
