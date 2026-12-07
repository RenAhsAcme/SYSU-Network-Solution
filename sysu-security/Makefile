include $(TOPDIR)/rules.mk

PKG_NAME:=sysu-security
PKG_VERSION:=1.1.0
PKG_RELEASE:=1
PKG_MAINTAINER:=RenAhsAcme
PKG_LICENSE:=GPL-3.0-only
PKGARCH:=all

include $(INCLUDE_DIR)/package.mk

define Package/sysu-security
  SECTION:=net
  CATEGORY:=Network
  TITLE:=SYSU Security with LuCI
  URL:=https://github.com/RenAhsAcme/SYSU-Network-Solution
  DEPENDS:=+luci-base +rpcd +ucode +ucode-mod-fs +ucode-mod-uci +ucode-mod-ubus +ucode-mod-socket +ip-full +nftables-json +flock
endef

define Package/sysu-security/description
  Pin trusted IPv4 and IPv6 gateways and filter IPv6 router advertisements.
  Event-driven, disabled by default, with a LuCI Services page.
endef

define Package/sysu-security/conffiles
/etc/config/sysu-security
endef

define Build/Compile
endef

define Package/sysu-security/install
	$(INSTALL_DIR) $(1)/etc/config $(1)/etc/init.d $(1)/etc/hotplug.d/iface $(1)/etc/uci-defaults
	$(INSTALL_CONF) ./files/sysu-security.config $(1)/etc/config/sysu-security
	$(INSTALL_BIN) ./files/sysu-security.defaults $(1)/etc/uci-defaults/95-sysu-security
	$(INSTALL_BIN) ./files/sysu-security.init $(1)/etc/init.d/sysu-security
	$(INSTALL_DATA) ./files/sysu-security.hotplug $(1)/etc/hotplug.d/iface/95-sysu-security
	$(INSTALL_DIR) $(1)/usr/libexec/sysu-security $(1)/usr/libexec/rpcd
	$(INSTALL_BIN) ./files/guard $(1)/usr/libexec/sysu-security/guard
	$(INSTALL_DATA) ./files/guard.uc $(1)/usr/libexec/sysu-security/guard.uc
	$(INSTALL_BIN) ./files/sysu-security.rpc $(1)/usr/libexec/rpcd/sysu-security
	$(INSTALL_DIR) $(1)/usr/share/rpcd/acl.d $(1)/usr/share/luci/menu.d $(1)/www/luci-static/resources/view
	$(INSTALL_DATA) ./files/sysu-security.acl.json $(1)/usr/share/rpcd/acl.d/sysu-security.json
	$(INSTALL_DATA) ./files/sysu-security.menu.json $(1)/usr/share/luci/menu.d/sysu-security.json
	$(INSTALL_DATA) ./files/sysu-security.js $(1)/www/luci-static/resources/view/sysu-security.js
endef

define Package/sysu-security/postinst
#!/bin/sh
[ -n "$${IPKG_INSTROOT}" ] || /etc/init.d/rpcd reload
endef

define Package/sysu-security/prerm
#!/bin/sh
[ -n "$${IPKG_INSTROOT}" ] || [ "$${PKG_UPGRADE}" = 1 ] || /usr/libexec/sysu-security/guard stop
endef

$(eval $(call BuildPackage,sysu-security))
