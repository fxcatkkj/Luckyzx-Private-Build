//! Scratch and sample layouts used while a connection processes a command.
use std::collections::VecDeque;

pub(super) fn decode_space(buffer: &mut Vec<f32>, samples: usize) -> &mut [f32] {
    buffer.clear();
    buffer.resize(samples, 0.0);
    buffer
}

pub(super) fn append(input: &mut Vec<f32>, bytes: &[u8], channels: usize, planar: bool) {
    let (samples, _) = bytes.as_chunks::<4>();
    let frames = samples.len() / channels;
    input.reserve(frames * channels);
    if planar && channels == 2 {
        let (left, right) = samples.split_at(frames);
        for (&l, &r) in left.iter().zip(right) {
            input.push(f32::from_le_bytes(l));
            input.push(f32::from_le_bytes(r));
        }
    } else {
        input.extend(samples[..frames * channels].iter().copied().map(f32::from_le_bytes));
    }
}

pub(super) fn write_frames(
    queue: &mut VecDeque<f32>, frames: usize, channels: usize, planar: bool, stride: usize,
    mut write: impl FnMut(usize, f32),
) {
    let out = queue.drain(..frames * channels);
    if planar && channels == 2 {
        for (i, sample) in out.enumerate() {
            write((i / 2) + (i % 2) * stride, sample);
        }
    } else {
        for (i, sample) in out.enumerate() {
            write(i, sample);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn scratch_is_zeroed_and_shared_across_channel_changes() {
        let mut space = Vec::new();
        let stereo = decode_space(&mut space, 11_520);
        stereo.fill(0.5);
        let ptr = stereo.as_ptr();
        let mono = decode_space(&mut space, 5760);
        assert_eq!(ptr, mono.as_ptr());
        assert!(mono.iter().all(|v| *v == 0.0));
        assert_eq!(ptr, decode_space(&mut space, 11_520).as_ptr());
    }

    #[test]
    fn layouts_ignore_partial_frames_and_preserve_flush_tail_and_stride() {
        for channels in [1, 2] {
            for planar_in in [false, true] {
                for planar_out in [false, true] {
                    let mut bytes: Vec<_> = (1..=5).flat_map(|i| (i as f32).to_le_bytes()).collect();
                    bytes.push(0xff);
                    let mut input = vec![0.0];
                    append(&mut input, &bytes, channels, planar_in);
                    let expected = match (channels, planar_in) {
                        (1, _) => vec![1., 2., 3., 4., 5.],
                        (2, true) => vec![1., 3., 2., 4.],
                        _ => vec![1., 2., 3., 4.],
                    };
                    assert_eq!(input[0], 0.);
                    assert_eq!(input[1..], expected);
                    let mut q = VecDeque::from(expected.clone());
                    let mut dst = [99.; 5];
                    write_frames(&mut q, 0, channels, planar_out, 3, |_, _| panic!());
                    write_frames(&mut q, 1, channels, planar_out, 3, |i, x| dst[i] = x);
                    let mut wanted = [99.; 5];
                    wanted[0] = expected[0];
                    if channels == 2 { wanted[if planar_out { 3 } else { 1 }] = expected[1]; }
                    assert_eq!(dst, wanted);
                    assert!(q.iter().eq(&expected[channels..]));
                }
            }
        }
    }
}
