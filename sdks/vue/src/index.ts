import { defineComponent, ref, onMounted, onUnmounted, h, PropType } from 'vue';
import { ProLeadFrame, ProLeadLeaveEvent, ProLeadEndedEvent, ProLeadCaptionEvent } from '@prolead/meet-embed';

export const ProLeadMeeting = defineComponent({
  name: 'ProLeadMeeting',
  props: {
    roomUrl: {
      type: String as PropType<string>,
      required: true
    },
    width: {
      type: [String, Number] as PropType<string | number>,
      default: '100%'
    },
    height: {
      type: [String, Number] as PropType<string | number>,
      default: '100%'
    },
    className: {
      type: String as PropType<string>,
      default: ''
    }
  },
  emits: ['leave', 'ended', 'caption'],
  setup(props, { emit }) {
    const containerRef = ref<HTMLDivElement | null>(null);
    let frame: ProLeadFrame | null = null;

    onMounted(() => {
      if (!containerRef.value) return;

      frame = new ProLeadFrame(containerRef.value, {
        roomUrl: props.roomUrl,
        width: '100%',
        height: '100%'
      });

      frame.on('leave', (e: ProLeadLeaveEvent) => emit('leave', e));
      frame.on('ended', (e: ProLeadEndedEvent) => emit('ended', e));
      frame.on('caption', (e: ProLeadCaptionEvent) => emit('caption', e));
    });

    onUnmounted(() => {
      frame?.destroy();
      frame = null;
    });

    return () =>
      h('div', {
        ref: containerRef,
        class: props.className,
        style: {
          width: typeof props.width === 'number' ? `${props.width}px` : props.width,
          height: typeof props.height === 'number' ? `${props.height}px` : props.height,
          position: 'relative'
        }
      });
  }
});
