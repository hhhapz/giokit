// SPDX-License-Identifier: Unlicense OR MIT

//go:build linux || freebsd

package vk

// giokit patch: descriptor updates, binds, image barriers and buffer to
// image copies built on the C stack.
// BuildWriteDescriptorSetImage points its write at a Go-allocated
// VkDescriptorImageInfo and CmdBindDescriptorSets takes a slice, so each
// textured draw allocated; these allocate nothing.

/*
#define VK_NO_PROTOTYPES 1
#define VK_DEFINE_NON_DISPATCHABLE_HANDLE(object) typedef uint64_t object;
#include <vulkan/vulkan.h>

static void gk_updateDescriptorImage(PFN_vkUpdateDescriptorSets f, VkDevice d, VkDescriptorSet set, uint32_t binding, VkDescriptorType typ, VkSampler sampler, VkImageView view, VkImageLayout layout) {
	VkDescriptorImageInfo info = {0};
	info.sampler = sampler;
	info.imageView = view;
	info.imageLayout = layout;
	VkWriteDescriptorSet w = {0};
	w.sType = VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET;
	w.dstSet = set;
	w.dstBinding = binding;
	w.descriptorCount = 1;
	w.descriptorType = typ;
	w.pImageInfo = &info;
	f(d, 1, &w, 0, NULL);
}

static void gk_imageBarrier(PFN_vkCmdPipelineBarrier f, VkCommandBuffer cmdBuf, VkPipelineStageFlags src, VkPipelineStageFlags dst, VkDependencyFlags flags, VkImageMemoryBarrier b) {
	f(cmdBuf, src, dst, flags, 0, NULL, 0, NULL, 1, &b);
}

static void gk_copyBufferToImage(PFN_vkCmdCopyBufferToImage f, VkCommandBuffer cmdBuf, VkBuffer src, VkImage dst, VkImageLayout layout, VkBufferImageCopy region) {
	f(cmdBuf, src, dst, layout, 1, &region);
}

static void gk_bindDescriptorSet(PFN_vkCmdBindDescriptorSets f, VkCommandBuffer cmdBuf, VkPipelineBindPoint point, VkPipelineLayout layout, VkDescriptorSet set) {
	f(cmdBuf, point, layout, 0, 1, &set, 0, NULL);
}
*/
import "C"

// UpdateDescriptorSetImage writes one image descriptor of set.
func UpdateDescriptorSetImage(d Device, set DescriptorSet, binding int, typ DescriptorType, sampler Sampler, view ImageView, layout ImageLayout) {
	C.gk_updateDescriptorImage(funcs.vkUpdateDescriptorSets, d, set, C.uint32_t(binding), typ, sampler, view, layout)
}

// CmdBindDescriptorSet binds set as set 0 of layout.
func CmdBindDescriptorSet(cmdBuf CommandBuffer, point PipelineBindPoint, layout PipelineLayout, set DescriptorSet) {
	C.gk_bindDescriptorSet(funcs.vkCmdBindDescriptorSets, cmdBuf, point, layout, set)
}

// CmdImageBarrier records one image memory barrier.
func CmdImageBarrier(cmdBuf CommandBuffer, srcStage, dstStage PipelineStageFlags, flags DependencyFlags, b ImageMemoryBarrier) {
	C.gk_imageBarrier(funcs.vkCmdPipelineBarrier, cmdBuf, srcStage, dstStage, flags, b)
}

// CmdCopyBufferToImage1 is CmdCopyBufferToImage without the allocation.
func CmdCopyBufferToImage1(cmdBuf CommandBuffer, src Buffer, dst Image, layout ImageLayout, region BufferImageCopy) {
	C.gk_copyBufferToImage(funcs.vkCmdCopyBufferToImage, cmdBuf, src, dst, layout, region)
}
